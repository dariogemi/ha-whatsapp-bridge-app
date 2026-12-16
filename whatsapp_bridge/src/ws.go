package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
)

type WSEnvelope struct {
	V         int         `json:"v"`
	Type      string      `json:"type"`
	AccountID string      `json:"account_id"`
	Seq       uint64      `json:"seq"`
	TS        string      `json:"ts"`
	Data      interface{} `json:"data"`
}

type WSRPCRequest struct {
	RequestID string          `json:"request_id"`
	Action    string          `json:"action"`
	AccountID string          `json:"account_id,omitempty"`
	Data      json.RawMessage `json:"data,omitempty"`
}

type WSRPCResponse struct {
	V         int         `json:"v"`
	Type      string      `json:"type"`
	AccountID string      `json:"account_id"`
	RequestID string      `json:"request_id"`
	OK        bool        `json:"ok"`
	Data      interface{} `json:"data,omitempty"`
	Error     string      `json:"error,omitempty"`
}

type wsClient struct {
	ch chan []byte
}

type EventHub struct {
	mu      sync.RWMutex
	clients map[*wsClient]struct{}
	seq     atomic.Uint64
}

func NewEventHub() *EventHub {
	return &EventHub{
		clients: make(map[*wsClient]struct{}),
	}
}

func (h *EventHub) ClientCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}

func (h *EventHub) addClient(c *wsClient) {
	h.mu.Lock()
	h.clients[c] = struct{}{}
	h.mu.Unlock()
}

func (h *EventHub) removeClient(c *wsClient) {
	h.mu.Lock()
	if _, ok := h.clients[c]; ok {
		delete(h.clients, c)
		close(c.ch)
	}
	h.mu.Unlock()
}

func (h *EventHub) makeEnvelope(eventType, accountID string, data interface{}) ([]byte, error) {
	if accountID == "" {
		accountID = defaultAccountID
	}
	env := WSEnvelope{
		V:         1,
		Type:      eventType,
		AccountID: accountID,
		Seq:       h.seq.Add(1),
		TS:        time.Now().UTC().Format(time.RFC3339),
		Data:      data,
	}
	return json.Marshal(env)
}

func (h *EventHub) Broadcast(eventType, accountID string, data interface{}) {
	raw, err := h.makeEnvelope(eventType, accountID, data)
	if err != nil {
		return
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for c := range h.clients {
		select {
		case c.ch <- raw:
		default:
			// Slow consumer: drop event rather than blocking broadcast
		}
	}
}

func (h *EventHub) sendOne(c *wsClient, payload []byte) {
	h.mu.RLock()
	_, ok := h.clients[c]
	h.mu.RUnlock()
	if !ok {
		return
	}
	select {
	case c.ch <- payload:
	default:
	}
}

func (m *BridgeManager) HandleWS(w http.ResponseWriter, r *http.Request) {
	if !m.checkAPIKey(r, true) {
		writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"ok": false, "details": "Invalid or missing API Key"})
		return
	}

	m.mu.RLock()
	allowCORS := m.cfg.AllowCORS
	m.mu.RUnlock()

	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		InsecureSkipVerify: allowCORS,
	})
	if err != nil {
		return
	}
	defer conn.CloseNow()

	client := &wsClient{ch: make(chan []byte, 64)}
	m.hub.addClient(client)
	defer m.hub.removeClient(client)

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	// Send initial status snapshot
	if raw, err := m.hub.makeEnvelope("status", defaultAccountID, m.statusSnapshot()); err == nil {
		m.hub.sendOne(client, raw)
	}
	// If QR is pending, push qr event immediately
	m.mu.RLock()
	qrPNG := m.qrPNG
	qrCode := m.qrCode
	connState := m.client != nil && m.client.IsConnected() && m.client.IsLoggedIn()
	m.mu.RUnlock()
	if !connState && len(qrPNG) > 0 {
		qrPayload := map[string]interface{}{
			"qr_pending":  true,
			"qr_code":     qrCode,
			"qr_data_url": "data:image/png;base64," + base64.StdEncoding.EncodeToString(qrPNG),
		}
		if raw, err := m.hub.makeEnvelope("qr", defaultAccountID, qrPayload); err == nil {
			m.hub.sendOne(client, raw)
		}
	}

	// Writer goroutine + 30s keepalive ping
	writerDone := make(chan struct{})
	go func() {
		defer close(writerDone)
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case msg, ok := <-client.ch:
				if !ok {
					return
				}
				wctx, wcancel := context.WithTimeout(ctx, 10*time.Second)
				err := conn.Write(wctx, websocket.MessageText, msg)
				wcancel()
				if err != nil {
					cancel()
					return
				}
			case <-ticker.C:
				pctx, pcancel := context.WithTimeout(ctx, 10*time.Second)
				err := conn.Ping(pctx)
				pcancel()
				if err != nil {
					cancel()
					return
				}
			}
		}
	}()

	// Reader loop for optional JSON RPC commands
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			break
		}
		var req WSRPCRequest
		if err := json.Unmarshal(data, &req); err != nil {
			continue
		}
		resp := m.handleWSCommand(ctx, req)
		if raw, err := json.Marshal(resp); err == nil {
			m.hub.sendOne(client, raw)
		}
	}
	cancel()
	<-writerDone
}

func (m *BridgeManager) handleWSCommand(ctx context.Context, req WSRPCRequest) WSRPCResponse {
	acc := req.AccountID
	if acc == "" {
		acc = defaultAccountID
	}
	resp := WSRPCResponse{
		V:         1,
		Type:      "response",
		AccountID: acc,
		RequestID: req.RequestID,
		OK:        true,
	}

	switch strings.ToLower(strings.TrimSpace(req.Action)) {
	case "ping":
		resp.Data = map[string]interface{}{"pong": true, "ts": time.Now().UTC().Format(time.RFC3339)}
	case "get_status":
		resp.Data = m.statusSnapshot()
	case "get_groups":
		groups, err := m.ListGroups(ctx, false)
		if err != nil {
			resp.OK = false
			resp.Error = err.Error()
		} else {
			resp.Data = map[string]interface{}{"groups": groups}
		}
	case "send_message":
		var p sendMessageRequest
		if err := json.Unmarshal(req.Data, &p); err != nil {
			resp.OK = false
			resp.Error = "invalid payload"
			return resp
		}
		res, err := m.executeRichSend(ctx, p)
		if err != nil || !res.OK {
			resp.OK = false
			if err != nil {
				resp.Error = err.Error()
			} else {
				resp.Error = res.Details
			}
		} else {
			resp.Data = res
		}
	case "send_poll":
		var p pollRequest
		if err := json.Unmarshal(req.Data, &p); err != nil {
			resp.OK = false
			resp.Error = "invalid payload"
			return resp
		}
		res, err := m.executePoll(ctx, p)
		if err != nil || !res.OK {
			resp.OK = false
			if err != nil {
				resp.Error = err.Error()
			} else {
				resp.Error = res.Details
			}
		} else {
			resp.Data = res
		}
	case "react":
		var p reactRequest
		if err := json.Unmarshal(req.Data, &p); err != nil {
			resp.OK = false
			resp.Error = "invalid payload"
			return resp
		}
		res, err := m.executeReact(ctx, p)
		if err != nil || !res.OK {
			resp.OK = false
			if err != nil {
				resp.Error = err.Error()
			} else {
				resp.Error = res.Details
			}
		} else {
			resp.Data = res
		}
	case "edit":
		var p editRequest
		if err := json.Unmarshal(req.Data, &p); err != nil {
			resp.OK = false
			resp.Error = "invalid payload"
			return resp
		}
		res, err := m.executeEdit(ctx, p)
		if err != nil || !res.OK {
			resp.OK = false
			if err != nil {
				resp.Error = err.Error()
			} else {
				resp.Error = res.Details
			}
		} else {
			resp.Data = res
		}
	case "revoke":
		var p revokeRequest
		if err := json.Unmarshal(req.Data, &p); err != nil {
			resp.OK = false
			resp.Error = "invalid payload"
			return resp
		}
		res, err := m.executeRevoke(ctx, p)
		if err != nil || !res.OK {
			resp.OK = false
			if err != nil {
				resp.Error = err.Error()
			} else {
				resp.Error = res.Details
			}
		} else {
			resp.Data = res
		}
	default:
		resp.OK = false
		resp.Error = "unknown action: " + req.Action
	}

	return resp
}

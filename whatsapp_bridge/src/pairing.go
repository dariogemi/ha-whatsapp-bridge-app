package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	"rsc.io/qr"
)

func (m *BridgeManager) setQR(code string) {
	var png []byte
	if code != "" {
		c, err := qr.Encode(code, qr.M)
		if err == nil {
			png = c.PNG()
		}
	}
	m.mu.Lock()
	m.qrCode = code
	m.qrPNG = png
	if code != "" {
		m.state = "qr_pending"
	}
	m.mu.Unlock()

	if code != "" && m.hub != nil {
		m.hub.Broadcast("qr", defaultAccountID, map[string]interface{}{
			"qr_pending":  true,
			"qr_code":     code,
			"qr_data_url": "data:image/png;base64," + base64.StdEncoding.EncodeToString(png),
		})
		m.hub.Broadcast("status", defaultAccountID, m.statusSnapshot())
	}
}

func (m *BridgeManager) clearQR() {
	m.mu.Lock()
	m.qrCode = ""
	m.qrPNG = nil
	m.mu.Unlock()
}

func (m *BridgeManager) serveQRHandler(w http.ResponseWriter, r *http.Request) {
	if !m.checkAPIKey(r, true) {
		writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"ok": false, "details": "Invalid or missing API Key"})
		return
	}
	m.mu.RLock()
	png := m.qrPNG
	conn := m.client != nil && m.client.IsConnected() && m.client.IsLoggedIn()
	m.mu.RUnlock()
	if conn || len(png) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(png)
}

func formatPairCode(raw string) string {
	clean := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(raw), "-", ""))
	if len(clean) == 8 {
		return clean[:4] + "-" + clean[4:]
	}
	return strings.TrimSpace(raw)
}

func (m *BridgeManager) PairPhone(ctx context.Context, rawPhone string) (string, error) {
	m.mu.RLock()
	cc := m.cfg.DefaultCountryCode
	cli := m.client
	st := m.state
	qrPending := m.qrCode != ""
	m.mu.RUnlock()

	if cli != nil && cli.IsConnected() && cli.IsLoggedIn() {
		return "", fmt.Errorf("already connected to WhatsApp; unlink first to pair a different number")
	}

	digits := sanitizeRecipient(rawPhone, cc)
	digits = strings.Split(digits, "@")[0]
	if len(digits) < 7 {
		return "", fmt.Errorf("invalid phone number")
	}

	// Ensure a live unlinked WebSocket / QR channel is open before requesting pairing code.
	if cli == nil || !cli.IsConnected() || (st != "qr_pending" && !qrPending) {
		if err := m.attachFreshClient(); err != nil {
			return "", fmt.Errorf("failed to start pairing session: %w", err)
		}
		deadline := time.Now().Add(6 * time.Second)
		for time.Now().Before(deadline) {
			m.mu.RLock()
			ready := m.client != nil && m.client.IsConnected() && m.qrCode != ""
			cli = m.client
			m.mu.RUnlock()
			if ready {
				break
			}
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(200 * time.Millisecond):
			}
		}
	}

	m.mu.RLock()
	cli = m.client
	m.mu.RUnlock()
	if cli == nil {
		return "", fmt.Errorf("WhatsApp client unavailable")
	}

	pctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	code, err := cli.PairPhone(pctx, digits, true, whatsmeow.PairClientChrome, "Chrome (Linux)")
	if err != nil {
		return "", fmt.Errorf("PairPhone failed: %w", err)
	}
	formatted := formatPairCode(code)

	m.mu.Lock()
	m.pairCode = formatted
	m.pairCodeExpiresAt = time.Now().Add(160 * time.Second)
	m.mu.Unlock()

	m.logs.Add("info", fmt.Sprintf("Generated 8-digit pairing code for %s", digits))
	if m.hub != nil {
		m.hub.Broadcast("pairing_code", defaultAccountID, map[string]interface{}{
			"code":           formatted,
			"phone":          digits,
			"expires_in_sec": 160,
		})
	}
	return formatted, nil
}

func (m *BridgeManager) handlePairPhone(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !m.checkAPIKey(r, false) {
		writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"ok": false, "details": "Invalid or missing API Key"})
		return
	}
	var req struct {
		Phone string `json:"phone"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Phone) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "phone is required"})
		return
	}
	code, err := m.PairPhone(r.Context(), req.Phone)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]interface{}{"ok": false, "details": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":             true,
		"code":           code,
		"expires_in_sec": 160,
	})
}

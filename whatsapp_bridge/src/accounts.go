package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

var validAccountIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

type AccountMeta struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	CreatedAt string `json:"created_at"`
}

type AccountSummary struct {
	ID               string `json:"id"`
	Label            string `json:"label"`
	IsDefault        bool   `json:"is_default"`
	Connected        bool   `json:"connected"`
	State            string `json:"state"`
	JID              string `json:"jid"`
	QRPending        bool   `json:"qr_pending"`
	MessagesSent     uint64 `json:"messages_sent"`
	MessagesReceived uint64 `json:"messages_received"`
	MessagesFailed   uint64 `json:"messages_failed"`
}

type AccountRegistry struct {
	mu           sync.RWMutex
	cfg          AppConfig
	cfgPath      string
	haManaged    bool
	storeDir     string
	accountsFile string
	meta         *MetaStore
	hub          *EventHub
	logs         *RingLogger
	accounts     map[string]*BridgeManager
	order        []string
}

func NewAccountRegistry(cfg AppConfig, cfgPath string, haManaged bool, storeDir string, meta *MetaStore) (*AccountRegistry, error) {
	if err := os.MkdirAll(storeDir, 0755); err != nil {
		return nil, fmt.Errorf("create store dir: %w", err)
	}

	reg := &AccountRegistry{
		cfg:          cfg,
		cfgPath:      cfgPath,
		haManaged:    haManaged,
		storeDir:     storeDir,
		accountsFile: filepath.Join(storeDir, "accounts.json"),
		meta:         meta,
		hub:          NewEventHub(),
		logs:         NewRingLogger(300),
		accounts:     make(map[string]*BridgeManager),
		order:        []string{defaultAccountID},
	}

	defMgr := newManagedBridge(defaultAccountID, "Default", cfg, cfgPath, haManaged, storeDir, meta, reg.hub, reg.logs, reg)
	reg.accounts[defaultAccountID] = defMgr
	reg.hub.registry = reg

	if raw, err := os.ReadFile(reg.accountsFile); err == nil {
		var saved []AccountMeta
		if jerr := json.Unmarshal(raw, &saved); jerr == nil {
			for _, a := range saved {
				id := strings.ToLower(strings.TrimSpace(a.ID))
				if id == "" || id == defaultAccountID || !validAccountIDRe.MatchString(id) {
					continue
				}
				if _, exists := reg.accounts[id]; exists {
					continue
				}
				lbl := strings.TrimSpace(a.Label)
				if lbl == "" {
					lbl = id
				}
				accDir := filepath.Join(storeDir, "accounts", id)
				mgr := newManagedBridge(id, lbl, cfg, cfgPath, haManaged, accDir, meta, reg.hub, reg.logs, reg)
				reg.accounts[id] = mgr
				reg.order = append(reg.order, id)
			}
		}
	}

	return reg, nil
}

func (r *AccountRegistry) persistLocked() error {
	var list []AccountMeta
	for _, id := range r.order {
		if id == defaultAccountID {
			continue
		}
		if mgr, ok := r.accounts[id]; ok {
			list = append(list, AccountMeta{
				ID:        id,
				Label:     mgr.label,
				CreatedAt: mgr.startedAt.UTC().Format(time.RFC3339),
			})
		}
	}
	if list == nil {
		list = []AccountMeta{}
	}
	raw, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(r.accountsFile, raw, 0644)
}

func (r *AccountRegistry) InitAll() {
	r.mu.RLock()
	list := make([]*BridgeManager, 0, len(r.order))
	for _, id := range r.order {
		if m, ok := r.accounts[id]; ok {
			list = append(list, m)
		}
	}
	r.mu.RUnlock()

	for _, mgr := range list {
		if err := mgr.InitAndConnect(); err != nil {
			r.logs.Add("error", fmt.Sprintf("Init account %s failed: %v", mgr.AccountID(), err))
		}
	}
}

func (r *AccountRegistry) CloseAll() {
	r.mu.RLock()
	list := make([]*BridgeManager, 0, len(r.accounts))
	for _, m := range r.accounts {
		list = append(list, m)
	}
	r.mu.RUnlock()

	for _, m := range list {
		m.CloseAccountOnly()
	}
	if r.meta != nil {
		_ = r.meta.Close()
	}
}

func (r *AccountRegistry) Get(accountID string) (*BridgeManager, bool) {
	id := strings.ToLower(strings.TrimSpace(accountID))
	if id == "" {
		id = defaultAccountID
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	mgr, ok := r.accounts[id]
	return mgr, ok
}

func (r *AccountRegistry) DefaultManager() *BridgeManager {
	mgr, _ := r.Get(defaultAccountID)
	return mgr
}

func (r *AccountRegistry) ResolveFromRequest(req *http.Request, bodyAccountID string) (*BridgeManager, error) {
	candidate := strings.TrimSpace(bodyAccountID)
	if candidate == "" {
		candidate = strings.TrimSpace(req.URL.Query().Get("account_id"))
	}
	if candidate == "" {
		candidate = strings.TrimSpace(req.Header.Get("X-Account-ID"))
	}
	if candidate == "" && req.Method == http.MethodPost && req.Body != nil {
		raw, err := io.ReadAll(io.LimitReader(req.Body, 2*1024*1024))
		if err == nil {
			req.Body = io.NopCloser(bytes.NewReader(raw))
			var peek struct {
				AccountID string `json:"account_id"`
			}
			if len(raw) > 0 && json.Unmarshal(raw, &peek) == nil {
				candidate = strings.TrimSpace(peek.AccountID)
			}
		}
	}
	if candidate == "" {
		candidate = defaultAccountID
	}
	mgr, ok := r.Get(candidate)
	if !ok {
		return nil, fmt.Errorf("unknown account_id %q", candidate)
	}
	return mgr, nil
}

func (r *AccountRegistry) List() []AccountSummary {
	r.mu.RLock()
	ids := append([]string(nil), r.order...)
	mgrs := make(map[string]*BridgeManager, len(r.accounts))
	for k, v := range r.accounts {
		mgrs[k] = v
	}
	r.mu.RUnlock()

	out := make([]AccountSummary, 0, len(ids))
	for _, id := range ids {
		m := mgrs[id]
		if m == nil {
			continue
		}
		conn := m.IsConnected()
		m.mu.RLock()
		out = append(out, AccountSummary{
			ID:               m.AccountID(),
			Label:            m.label,
			IsDefault:        m.AccountID() == defaultAccountID,
			Connected:        conn,
			State:            m.state,
			JID:              m.jid,
			QRPending:        m.qrCode != "" && !conn,
			MessagesSent:     m.messagesSent,
			MessagesReceived: m.messagesReceived,
			MessagesFailed:   m.messagesFailed,
		})
		m.mu.RUnlock()
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].IsDefault != out[j].IsDefault {
			return out[i].IsDefault
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (r *AccountRegistry) Create(rawID, rawLabel string, autoConnect bool) (*BridgeManager, error) {
	id := strings.ToLower(strings.TrimSpace(rawID))
	if id == "" || id == defaultAccountID || !validAccountIDRe.MatchString(id) {
		return nil, fmt.Errorf("invalid account id %q (lowercase a-z, 0-9, -, _; max 32 chars; cannot be 'default')", rawID)
	}
	label := strings.TrimSpace(rawLabel)
	if label == "" {
		label = id
	}

	r.mu.Lock()
	if _, exists := r.accounts[id]; exists {
		r.mu.Unlock()
		return nil, fmt.Errorf("account %q already exists", id)
	}
	cfg := r.cfg
	accDir := filepath.Join(r.storeDir, "accounts", id)
	mgr := newManagedBridge(id, label, cfg, r.cfgPath, r.haManaged, accDir, r.meta, r.hub, r.logs, r)
	r.accounts[id] = mgr
	r.order = append(r.order, id)
	if err := r.persistLocked(); err != nil {
		delete(r.accounts, id)
		r.order = r.order[:len(r.order)-1]
		r.mu.Unlock()
		return nil, err
	}
	r.mu.Unlock()

	if autoConnect {
		if err := mgr.InitAndConnect(); err != nil {
			r.logs.Add("error", fmt.Sprintf("Failed starting account %s: %v", id, err))
		}
	}
	r.logs.Add("info", fmt.Sprintf("Created WhatsApp account %q (%s)", id, label))
	if r.hub != nil {
		r.hub.Broadcast("accounts_updated", defaultAccountID, map[string]interface{}{"accounts": r.List()})
	}
	return mgr, nil
}

func (r *AccountRegistry) Delete(rawID string) error {
	id := strings.ToLower(strings.TrimSpace(rawID))
	if id == "" || id == defaultAccountID {
		return fmt.Errorf("cannot delete default account")
	}

	r.mu.Lock()
	mgr, ok := r.accounts[id]
	if !ok {
		r.mu.Unlock()
		return fmt.Errorf("account %q not found", id)
	}
	delete(r.accounts, id)
	newOrder := make([]string, 0, len(r.order))
	for _, cur := range r.order {
		if cur != id {
			newOrder = append(newOrder, cur)
		}
	}
	r.order = newOrder
	_ = r.persistLocked()
	r.mu.Unlock()

	mgr.CloseAccountOnly()
	accDir := filepath.Join(r.storeDir, "accounts", id)
	_ = os.RemoveAll(accDir)
	r.logs.Add("info", fmt.Sprintf("Deleted WhatsApp account %q", id))
	if r.hub != nil {
		r.hub.Broadcast("accounts_updated", defaultAccountID, map[string]interface{}{"accounts": r.List()})
	}
	return nil
}

func (r *AccountRegistry) UpdateConfig(updated AppConfig) {
	r.mu.Lock()
	r.cfg = updated
	for _, mgr := range r.accounts {
		mgr.mu.Lock()
		mgr.cfg = updated
		mgr.mu.Unlock()
	}
	r.mu.Unlock()
}

func (r *AccountRegistry) handleAccounts(w http.ResponseWriter, req *http.Request) {
	def := r.DefaultManager()
	if !def.checkAPIKey(req, false) {
		writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"ok": false, "details": "Invalid or missing API Key"})
		return
	}

	switch req.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ok":       true,
			"accounts": r.List(),
		})
	case http.MethodPost:
		var body struct {
			ID          string `json:"id"`
			Label       string `json:"label"`
			AutoConnect *bool  `json:"auto_connect"`
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "Invalid JSON"})
			return
		}
		autoConn := true
		if body.AutoConnect != nil {
			autoConn = *body.AutoConnect
		}
		mgr, err := r.Create(body.ID, body.Label, autoConn)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": err.Error()})
			return
		}
		writeJSON(w, http.StatusCreated, map[string]interface{}{
			"ok":         true,
			"account_id": mgr.AccountID(),
			"label":      mgr.label,
			"accounts":   r.List(),
		})
	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

func (r *AccountRegistry) handleAccountByID(w http.ResponseWriter, req *http.Request) {
	def := r.DefaultManager()
	if !def.checkAPIKey(req, false) {
		writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"ok": false, "details": "Invalid or missing API Key"})
		return
	}
	id := strings.TrimPrefix(req.URL.Path, "/api/accounts/")
	if id == "" || strings.Contains(id, "/") {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "invalid account id"})
		return
	}
	if req.Method != http.MethodDelete {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := r.Delete(id); err != nil {
		code := http.StatusNotFound
		if strings.Contains(err.Error(), "default") {
			code = http.StatusBadRequest
		}
		writeJSON(w, code, map[string]interface{}{"ok": false, "details": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "deleted": id, "accounts": r.List()})
}

func (r *AccountRegistry) forAccount(handler func(m *BridgeManager, w http.ResponseWriter, req *http.Request)) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		def := r.DefaultManager()
		if !def.checkAPIKey(req, false) {
			writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"ok": false, "details": "Invalid or missing API Key"})
			return
		}
		mgr, err := r.ResolveFromRequest(req, "")
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]interface{}{"ok": false, "details": err.Error()})
			return
		}
		handler(mgr, w, req)
	}
}

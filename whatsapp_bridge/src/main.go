package main

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	_ "github.com/mattn/go-sqlite3"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
)

//go:embed ui/index.html
var uiFS embed.FS

type RingLogger struct {
	mu    sync.Mutex
	lines []string
	cap   int
}

func NewRingLogger(capacity int) *RingLogger {
	return &RingLogger{cap: capacity, lines: make([]string, 0, capacity)}
}

func (r *RingLogger) Add(level, msg string) {
	line := fmt.Sprintf("[%s] [%s] %s", time.Now().Format("15:04:05"), strings.ToUpper(level), msg)
	fmt.Println(line)
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.lines) >= r.cap {
		copy(r.lines, r.lines[1:])
		r.lines[len(r.lines)-1] = line
	} else {
		r.lines = append(r.lines, line)
	}
}

func (r *RingLogger) Snapshot() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, len(r.lines))
	copy(out, r.lines)
	return out
}

type BridgeManager struct {
	mu                sync.RWMutex
	cfg               AppConfig
	cfgPath           string
	haManaged         bool
	storeDir          string
	container         *sqlstore.Container
	client            *whatsmeow.Client
	meta              *MetaStore
	hub               *EventHub
	bcast             *BroadcastQueue
	state             string
	jid               string
	qrCode            string
	qrPNG             []byte
	pairCode          string
	pairCodeExpiresAt time.Time
	lastError         string
	startedAt         time.Time
	messagesSent      uint64
	messagesReceived  uint64
	messagesFailed    uint64
	groupsCache       []ChatSummary
	groupsFetchedAt   time.Time
	logs              *RingLogger
	restarting        bool
}

func NewBridgeManager(cfg AppConfig, cfgPath string, haManaged bool, storeDir string, meta *MetaStore) *BridgeManager {
	mgr := &BridgeManager{
		cfg:       cfg,
		cfgPath:   cfgPath,
		haManaged: haManaged,
		storeDir:  storeDir,
		meta:      meta,
		hub:       NewEventHub(),
		state:     "starting",
		startedAt: time.Now(),
		logs:      NewRingLogger(300),
	}
	mgr.bcast = NewBroadcastQueue(mgr)
	return mgr
}

func (m *BridgeManager) Close() {
	if m.bcast != nil {
		m.bcast.Close()
	}
	if m.meta != nil {
		_ = m.meta.Close()
	}
	m.mu.RLock()
	cli := m.client
	m.mu.RUnlock()
	if cli != nil {
		cli.Disconnect()
	}
}

func (m *BridgeManager) setState(st, errMsg string) {
	m.mu.Lock()
	m.state = st
	m.lastError = errMsg
	m.mu.Unlock()

	if m.hub != nil {
		m.hub.Broadcast("status", defaultAccountID, m.statusSnapshot())
	}
}

func (m *BridgeManager) InitAndConnect() error {
	if err := os.MkdirAll(m.storeDir, 0755); err != nil {
		return fmt.Errorf("create store dir: %w", err)
	}
	dbPath := filepath.ToSlash(filepath.Join(m.storeDir, "whatsapp.db"))
	waLevel := strings.ToUpper(m.cfg.LogLevel)
	if waLevel != "DEBUG" && waLevel != "INFO" && waLevel != "WARN" && waLevel != "ERROR" {
		waLevel = "INFO"
	}
	dbLevel := "ERROR"
	if waLevel == "DEBUG" {
		dbLevel = "DEBUG"
	}
	dbLog := waLog.Stdout("Database", dbLevel, true)
	container, err := sqlstore.New(context.Background(), "sqlite3", fmt.Sprintf("file:%s?_foreign_keys=on&_busy_timeout=5000", dbPath), dbLog)
	if err != nil {
		return fmt.Errorf("open sqlstore: %w", err)
	}
	m.mu.Lock()
	m.container = container
	m.mu.Unlock()

	return m.attachFreshClient()
}

func (m *BridgeManager) attachFreshClient() error {
	m.mu.RLock()
	container := m.container
	m.mu.RUnlock()

	deviceStore, err := container.GetFirstDevice(context.Background())
	if err != nil {
		if err == sql.ErrNoRows {
			deviceStore = container.NewDevice()
			m.logs.Add("info", "No existing device found; created new device store for QR pairing.")
		} else {
			return fmt.Errorf("get first device: %w", err)
		}
	}

	cliLog := waLog.Stdout("WhatsApp", "WARN", true)
	client := whatsmeow.NewClient(deviceStore, cliLog)
	if client == nil {
		return fmt.Errorf("failed to create whatsmeow client")
	}

	client.AddEventHandler(func(evt interface{}) {
		switch v := evt.(type) {
		case *events.Connected:
			m.clearQR()
			jidStr := ""
			if client.Store.ID != nil {
				jidStr = client.Store.ID.String()
			}
			m.mu.Lock()
			m.state = "connected"
			m.jid = jidStr
			m.lastError = ""
			m.pairCode = ""
			m.pairCodeExpiresAt = time.Time{}
			m.mu.Unlock()
			m.logs.Add("info", fmt.Sprintf("Connected to WhatsApp as %s", jidStr))
			if m.hub != nil {
				m.hub.Broadcast("status", defaultAccountID, m.statusSnapshot())
			}

		case *events.Disconnected:
			m.mu.RLock()
			autoRec := m.cfg.AutoReconnect
			st := m.state
			m.mu.RUnlock()
			if st != "logged_out" {
				m.setState("disconnected", "Disconnected from WhatsApp")
				m.logs.Add("warn", "Disconnected from WhatsApp")
				if autoRec {
					go m.reconnectAsync(5 * time.Second)
				}
			}

		case *events.LoggedOut:
			m.clearQR()
			m.mu.Lock()
			m.state = "logged_out"
			m.jid = ""
			m.pairCode = ""
			m.pairCodeExpiresAt = time.Time{}
			m.lastError = fmt.Sprintf("Logged out (%v)", v.Reason)
			m.mu.Unlock()
			m.logs.Add("warn", "Device logged out; clearing session and requesting new QR.")
			if m.hub != nil {
				m.hub.Broadcast("status", defaultAccountID, m.statusSnapshot())
			}
			go m.resetSessionForQR()

		case *events.Message:
			go m.handleIncomingMessage(client, v)
		}
	})

	m.mu.Lock()
	if m.client != nil {
		m.client.Disconnect()
	}
	m.client = client
	m.mu.Unlock()

	return m.connectClient(client)
}

func (m *BridgeManager) connectClient(client *whatsmeow.Client) error {
	if client.Store.ID == nil {
		qrChan, err := client.GetQRChannel(context.Background())
		if err != nil {
			m.setState("error", err.Error())
			return err
		}
		if err := client.Connect(); err != nil {
			m.setState("error", err.Error())
			return err
		}
		m.logs.Add("info", "Waiting for QR code scan or 8-digit pairing code...")
		go func() {
			for evt := range qrChan {
				switch evt.Event {
				case "code":
					m.setQR(evt.Code)
					m.logs.Add("info", "Fresh QR code generated (ready at /api/qr.png).")
				case "success":
					m.clearQR()
					m.logs.Add("info", "QR pairing succeeded.")
					return
				case "timeout":
					m.clearQR()
					m.setState("qr_timeout", "QR expired; click Reconectar or Nuevo QR.")
					m.logs.Add("warn", "QR code timed out.")
					return
				}
			}
		}()
		return nil
	}

	m.setState("connecting", "")
	if err := client.Connect(); err != nil {
		m.setState("error", err.Error())
		m.logs.Add("error", fmt.Sprintf("Connect failed: %v", err))
		return err
	}
	return nil
}

func (m *BridgeManager) reconnectAsync(delay time.Duration) {
	time.Sleep(delay)
	m.mu.Lock()
	if m.restarting || m.client == nil || m.state == "logged_out" {
		m.mu.Unlock()
		return
	}
	if m.client.IsConnected() {
		m.mu.Unlock()
		return
	}
	m.restarting = true
	cli := m.client
	m.mu.Unlock()

	defer func() {
		m.mu.Lock()
		m.restarting = false
		m.mu.Unlock()
	}()

	m.logs.Add("info", "Attempting WhatsApp reconnect...")
	_ = m.connectClient(cli)
}

func (m *BridgeManager) resetSessionForQR() {
	m.mu.RLock()
	cli := m.client
	m.mu.RUnlock()
	if cli != nil && cli.Store != nil && cli.Store.ID != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		_ = cli.Logout(ctx)
		cancel()
		_ = cli.Store.Delete(context.Background())
		cli.Disconnect()
	}
	m.clearQR()
	m.mu.Lock()
	m.pairCode = ""
	m.pairCodeExpiresAt = time.Time{}
	m.mu.Unlock()
	if err := m.attachFreshClient(); err != nil {
		m.logs.Add("error", fmt.Sprintf("Failed to restart QR pairing: %v", err))
	}
}

func (m *BridgeManager) IsConnected() bool {
	m.mu.RLock()
	cli := m.client
	m.mu.RUnlock()
	return cli != nil && cli.IsConnected() && cli.IsLoggedIn()
}

func sanitizeRecipient(raw string, defaultCC string) string {
	val := strings.TrimSpace(raw)
	if val == "" {
		return ""
	}
	if strings.Contains(val, "@") {
		return val
	}
	digits := nonDigitRe.ReplaceAllString(val, "")
	cc := strings.TrimSpace(defaultCC)
	if cc != "" && digits != "" {
		if strings.HasPrefix(digits, "0") && len(digits) >= 8 && len(digits) <= 10 {
			digits = cc + strings.TrimLeft(digits, "0")
		} else if len(digits) <= 9 && !strings.HasPrefix(digits, cc) {
			digits = cc + digits
		}
	}
	return digits
}

func getLANIPs() []string {
	var ips []string
	ifaces, err := net.Interfaces()
	if err != nil {
		return ips
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			if ipnet, ok := addr.(*net.IPNet); ok {
				if v4 := ipnet.IP.To4(); v4 != nil {
					ips = append(ips, v4.String())
				}
			}
		}
	}
	return ips
}

func writeJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (m *BridgeManager) statusSnapshot() map[string]interface{} {
	conn := m.IsConnected()
	m.mu.RLock()
	st := m.state
	jid := m.jid
	qrPend := m.qrCode != "" && !conn
	lastErr := m.lastError
	port := m.cfg.APIPort
	sent := m.messagesSent
	recv := m.messagesReceived
	failed := m.messagesFailed
	mode := "desktop"
	if m.haManaged {
		mode = "ha_addon"
	}
	uptime := int(time.Since(m.startedAt).Seconds())
	pCode := m.pairCode
	pExp := m.pairCodeExpiresAt
	m.mu.RUnlock()

	wsClients := 0
	if m.hub != nil {
		wsClients = m.hub.ClientCount()
	}

	out := map[string]interface{}{
		"ok":                true,
		"version":           bridgeVersion,
		"account_id":        defaultAccountID,
		"connected":         conn,
		"bridge":            conn,
		"qr_pending":        qrPend,
		"state":             st,
		"jid":               jid,
		"last_error":        lastErr,
		"api_port":          port,
		"lan_ips":           getLANIPs(),
		"uptime_sec":        uptime,
		"messages_sent":     sent,
		"messages_received": recv,
		"messages_failed":   failed,
		"ws_clients":        wsClients,
		"mode":              mode,
	}
	if !conn && pCode != "" && time.Now().Before(pExp) {
		out["pair_code"] = pCode
		out["pair_code_expires_sec"] = int(time.Until(pExp).Seconds())
	}
	return out
}

func (m *BridgeManager) withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.mu.RLock()
		allow := m.cfg.AllowCORS
		m.mu.RUnlock()
		if allow {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "*")
			if strings.EqualFold(r.Header.Get("Access-Control-Request-Private-Network"), "true") {
				w.Header().Set("Access-Control-Allow-Private-Network", "true")
			}
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusOK)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (m *BridgeManager) buildMux() http.Handler {
	mux := http.NewServeMux()

	serveUI := func(w http.ResponseWriter, r *http.Request) {
		data, err := uiFS.ReadFile("ui/index.html")
		if err != nil {
			http.Error(w, "UI missing", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(data)
	}
	mux.HandleFunc("/", serveUI)
	mux.HandleFunc("/admin", serveUI)

	// Public lightweight healthcheck (v1.0 backward-compatible contract)
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		conn := m.IsConnected()
		m.mu.RLock()
		st := m.state
		jid := m.jid
		qrPend := m.qrCode != "" && !conn
		port := m.cfg.APIPort
		mode := "desktop"
		if m.haManaged {
			mode = "ha_addon"
		}
		uptime := int(time.Since(m.startedAt).Seconds())
		m.mu.RUnlock()

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ok":         true,
			"bridge":     conn,
			"connected":  conn,
			"qr_pending": qrPend,
			"state":      st,
			"jid":        jid,
			"api_port":   port,
			"uptime_sec": uptime,
			"mode":       mode,
			"service":    "whatsapp-bridge-studio",
			"version":    bridgeVersion,
			"account_id": defaultAccountID,
		})
	})

	mux.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) {
		if !m.checkAPIKey(r, false) {
			writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"ok": false, "details": "Invalid or missing API Key"})
			return
		}
		writeJSON(w, http.StatusOK, m.statusSnapshot())
	})

	mux.HandleFunc("/qr.png", m.serveQRHandler)
	mux.HandleFunc("/api/qr.png", m.serveQRHandler)
	mux.HandleFunc("/api/pair-phone", m.handlePairPhone)
	mux.HandleFunc("/api/ws", m.HandleWS)

	mux.HandleFunc("/api/logs", func(w http.ResponseWriter, r *http.Request) {
		if !m.checkAPIKey(r, false) {
			writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"ok": false, "details": "Invalid or missing API Key"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "lines": m.logs.Snapshot()})
	})

	mux.HandleFunc("/api/events", func(w http.ResponseWriter, r *http.Request) {
		if !m.checkAPIKey(r, false) {
			writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"ok": false, "details": "Invalid or missing API Key"})
			return
		}
		limit := 50
		if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
			if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 200 {
				limit = n
			}
		}
		eventsList, err := m.meta.ListRecentEvents(limit)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]interface{}{"ok": false, "details": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "events": eventsList})
	})

	mux.HandleFunc("/api/config", func(w http.ResponseWriter, r *http.Request) {
		if !m.checkAPIKey(r, false) {
			writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"ok": false, "details": "Invalid or missing API Key"})
			return
		}
		if r.Method == http.MethodGet {
			m.mu.RLock()
			c := m.cfg
			ha := m.haManaged
			m.mu.RUnlock()
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"api_port":               c.APIPort,
				"bind_host":              c.BindHost,
				"store_dir":              c.StoreDir,
				"require_api_key":        c.RequireAPIKey,
				"allow_cors":             c.AllowCORS,
				"default_country_code":   c.DefaultCountryCode,
				"log_level":              c.LogLevel,
				"auto_reconnect":         c.AutoReconnect,
				"incoming_messages_mode": c.IncomingMessagesMode,
				"incoming_log_level":     c.IncomingLogLevel,
				"detect_own_messages":    c.DetectOwnMessages,
				"allowed_groups":         c.AllowedGroups,
				"allowed_numbers":        c.AllowedNumbers,
				"media_download_path":    c.MediaDownloadPath,
				"media_max_mb":           c.MediaMaxMB,
				"media_retention_days":   c.MediaRetentionDays,
				"webhook_url":            c.WebhookURL,
				"has_webhook_secret":     strings.TrimSpace(c.WebhookSecret) != "",
				"typing_simulation":      c.TypingSimulation,
				"broadcast_delay_ms":     c.BroadcastDelayMs,
				"has_api_key":            strings.TrimSpace(c.APIKey) != "",
				"ha_managed":             ha,
			})
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		m.mu.RLock()
		ha := m.haManaged
		cfgPath := m.cfgPath
		cur := m.cfg
		m.mu.RUnlock()
		if ha || cfgPath == "" {
			writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "Configuración administrada por Home Assistant"})
			return
		}
		var req map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "Invalid JSON"})
			return
		}
		updated := cur
		if v, ok := req["api_port"].(float64); ok && int(v) >= 1024 && int(v) <= 65535 {
			updated.APIPort = int(v)
		}
		if v, ok := req["bind_host"].(string); ok && strings.TrimSpace(v) != "" {
			updated.BindHost = strings.TrimSpace(v)
		}
		if v, ok := req["default_country_code"].(string); ok {
			updated.DefaultCountryCode = nonDigitRe.ReplaceAllString(v, "")
		}
		if v, ok := req["log_level"].(string); ok && v != "" {
			updated.LogLevel = v
		}
		if v, ok := req["allow_cors"].(bool); ok {
			updated.AllowCORS = v
		}
		if v, ok := req["auto_reconnect"].(bool); ok {
			updated.AutoReconnect = v
		}
		if v, ok := req["require_api_key"].(bool); ok {
			updated.RequireAPIKey = v
		}
		if v, ok := req["api_key"].(string); ok {
			updated.APIKey = strings.TrimSpace(v)
		}
		if v, ok := req["incoming_messages_mode"].(string); ok {
			updated.IncomingMessagesMode = v
		}
		if v, ok := req["incoming_log_level"].(string); ok {
			updated.IncomingLogLevel = v
		}
		if v, ok := req["detect_own_messages"].(bool); ok {
			updated.DetectOwnMessages = v
		}
		if v, ok := req["media_download_path"].(string); ok {
			updated.MediaDownloadPath = v
		}
		if v, ok := req["media_max_mb"].(float64); ok {
			updated.MediaMaxMB = int(v)
		}
		if v, ok := req["media_retention_days"].(float64); ok {
			updated.MediaRetentionDays = int(v)
		}
		if v, ok := req["webhook_url"].(string); ok {
			updated.WebhookURL = strings.TrimSpace(v)
		}
		if v, ok := req["webhook_secret"].(string); ok && v != "" {
			updated.WebhookSecret = v
		}
		if v, ok := req["typing_simulation"].(bool); ok {
			updated.TypingSimulation = v
		}
		if v, ok := req["broadcast_delay_ms"].(float64); ok {
			updated.BroadcastDelayMs = int(v)
		}
		if v, ok := req["allowed_groups"].([]interface{}); ok {
			arr := make([]string, 0, len(v))
			for _, it := range v {
				if s, ok := it.(string); ok && strings.TrimSpace(s) != "" {
					arr = append(arr, strings.TrimSpace(s))
				}
			}
			updated.AllowedGroups = arr
		}
		if v, ok := req["allowed_numbers"].([]interface{}); ok {
			arr := make([]string, 0, len(v))
			for _, it := range v {
				if s, ok := it.(string); ok && strings.TrimSpace(s) != "" {
					arr = append(arr, strings.TrimSpace(s))
				}
			}
			updated.AllowedNumbers = arr
		}

		if err := validateConfig(&updated); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": err.Error()})
			return
		}

		restartReq := updated.APIPort != cur.APIPort || updated.BindHost != cur.BindHost
		raw, _ := json.MarshalIndent(updated, "", "  ")
		if err := os.WriteFile(cfgPath, raw, 0644); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]interface{}{"ok": false, "details": err.Error()})
			return
		}
		m.mu.Lock()
		m.cfg = updated
		m.mu.Unlock()
		m.logs.Add("info", fmt.Sprintf("Config saved (port=%d host=%s restart_required=%v)", updated.APIPort, updated.BindHost, restartReq))
		writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "restart_required": restartReq})
	})

	mux.HandleFunc("/api/reconnect", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !m.checkAPIKey(r, false) {
			writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"ok": false, "details": "Invalid or missing API Key"})
			return
		}
		go func() {
			m.mu.RLock()
			cli := m.client
			m.mu.RUnlock()
			if cli != nil {
				cli.Disconnect()
			}
			time.Sleep(500 * time.Millisecond)
			_ = m.attachFreshClient()
		}()
		writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true})
	})

	mux.HandleFunc("/api/logout", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !m.checkAPIKey(r, false) {
			writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"ok": false, "details": "Invalid or missing API Key"})
			return
		}
		go m.resetSessionForQR()
		writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true})
	})

	// Outbound & Group endpoints
	mux.HandleFunc("/api/ha-send", m.handleHASend)
	mux.HandleFunc("/api/send", m.handleSend)
	mux.HandleFunc("/api/groups", m.handleGroups)
	mux.HandleFunc("/api/group/subject", m.handleGroupSubject)
	mux.HandleFunc("/api/group/picture", m.handleGroupPicture)
	mux.HandleFunc("/api/poll", m.handlePoll)
	mux.HandleFunc("/api/react", m.handleReact)
	mux.HandleFunc("/api/edit", m.handleEdit)
	mux.HandleFunc("/api/revoke", m.handleRevoke)
	mux.HandleFunc("/api/event", m.handleEventSend)
	mux.HandleFunc("/api/location", m.handleLocation)
	mux.HandleFunc("/api/contact", m.handleContact)
	mux.HandleFunc("/api/mark-read", m.handleMarkRead)
	mux.HandleFunc("/api/broadcast", m.handleBroadcast)
	mux.HandleFunc("/api/jobs", m.handleJobs)
	mux.HandleFunc("/api/jobs/", m.handleJobs)

	return m.withCORS(mux)
}

func main() {
	cfgFlag := flag.String("config", "", "Path to desktop config.json")
	haFlag := flag.String("ha-options", "", "Path to Home Assistant /data/options.json")
	storeFlag := flag.String("store-dir", "", "Directory for whatsapp.db session store")
	flag.Parse()

	cfg := defaultConfig()
	haManaged := false

	if *haFlag != "" {
		haManaged = true
		if raw, err := os.ReadFile(*haFlag); err == nil {
			_ = json.Unmarshal(raw, &cfg)
		}
	} else if *cfgFlag != "" {
		if raw, err := os.ReadFile(*cfgFlag); err == nil {
			_ = json.Unmarshal(raw, &cfg)
		} else {
			_ = os.MkdirAll(filepath.Dir(*cfgFlag), 0755)
			b, _ := json.MarshalIndent(cfg, "", "  ")
			_ = os.WriteFile(*cfgFlag, b, 0644)
		}
	}

	if err := validateConfig(&cfg); err != nil {
		fmt.Fprintf(os.Stderr, "[FATAL] Invalid configuration: %v\n", err)
		os.Exit(1)
	}

	storeDir := cfg.StoreDir
	if *storeFlag != "" {
		storeDir = *storeFlag
	}
	if storeDir == "" {
		storeDir = "./store"
	}

	metaPath := filepath.Join(storeDir, "bridge_meta.db")
	meta, err := OpenMetaStore(metaPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[FATAL] Failed opening metadata store %s: %v\n", metaPath, err)
		os.Exit(1)
	}

	mgr := NewBridgeManager(cfg, *cfgFlag, haManaged, storeDir, meta)
	mgr.logs.Add("info", fmt.Sprintf("Starting WhatsApp Bridge Studio v%s (port=%d, ha=%v, store=%s)", bridgeVersion, cfg.APIPort, haManaged, storeDir))

	stopRetention := make(chan struct{})
	go mgr.startRetentionLoop(stopRetention)

	if err := mgr.InitAndConnect(); err != nil {
		mgr.logs.Add("error", fmt.Sprintf("Init failed: %v", err))
	}

	addr := fmt.Sprintf("%s:%d", cfg.BindHost, cfg.APIPort)
	srv := &http.Server{
		Addr:              addr,
		Handler:           mgr.buildMux(),
		ReadHeaderTimeout: 15 * time.Second,
	}

	go func() {
		mgr.logs.Add("info", fmt.Sprintf("HTTP server listening on http://%s", addr))
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			mgr.logs.Add("error", fmt.Sprintf("HTTP server stopped: %v", err))
			os.Exit(1)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh
	mgr.logs.Add("info", "Shutting down gracefully...")
	close(stopRetention)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
	mgr.Close()
}

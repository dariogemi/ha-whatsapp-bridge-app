package main

import (
	"bytes"
	"context"
	"database/sql"
	"embed"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	_ "github.com/mattn/go-sqlite3"
	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
	"google.golang.org/protobuf/proto"
	"rsc.io/qr"
)

//go:embed ui/index.html
var uiFS embed.FS

const maxDownloadBytes = 50 * 1024 * 1024 // 50 MB

type AppConfig struct {
	APIPort            int    `json:"api_port"`
	BindHost           string `json:"bind_host"`
	StoreDir           string `json:"store_dir"`
	APIKey             string `json:"api_key"`
	AllowCORS          bool   `json:"allow_cors"`
	DefaultCountryCode string `json:"default_country_code"`
	LogLevel           string `json:"log_level"`
	AutoReconnect      bool   `json:"auto_reconnect"`
	WatchdogSec        int    `json:"watchdog_interval_sec,omitempty"`
}

func defaultConfig() AppConfig {
	return AppConfig{
		APIPort:            8765,
		BindHost:           "0.0.0.0",
		StoreDir:           "./store",
		APIKey:             "",
		AllowCORS:          true,
		DefaultCountryCode: "598",
		LogLevel:           "info",
		AutoReconnect:      true,
		WatchdogSec:        15,
	}
}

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
	mu           sync.RWMutex
	cfg          AppConfig
	cfgPath      string
	haManaged    bool
	storeDir     string
	container    *sqlstore.Container
	client       *whatsmeow.Client
	state        string
	jid          string
	qrCode       string
	qrPNG        []byte
	lastError    string
	startedAt    time.Time
	messagesSent uint64
	logs         *RingLogger
	restarting   bool
}

func NewBridgeManager(cfg AppConfig, cfgPath string, haManaged bool, storeDir string) *BridgeManager {
	return &BridgeManager{
		cfg:       cfg,
		cfgPath:   cfgPath,
		haManaged: haManaged,
		storeDir:  storeDir,
		state:     "starting",
		startedAt: time.Now(),
		logs:      NewRingLogger(250),
	}
}

func (m *BridgeManager) setState(st, errMsg string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.state = st
	m.lastError = errMsg
}

func (m *BridgeManager) setQR(code string) {
	var png []byte
	if code != "" {
		c, err := qr.Encode(code, qr.M)
		if err == nil {
			png = c.PNG()
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.qrCode = code
	m.qrPNG = png
	if code != "" {
		m.state = "qr_pending"
	}
}

func (m *BridgeManager) clearQR() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.qrCode = ""
	m.qrPNG = nil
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
	dbLog := waLog.Stdout("Database", waLevel, true)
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
			m.mu.Unlock()
			m.logs.Add("info", fmt.Sprintf("Connected to WhatsApp as %s", jidStr))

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
			m.lastError = fmt.Sprintf("Logged out (%v)", v.Reason)
			m.mu.Unlock()
			m.logs.Add("warn", "Device logged out; clearing session and requesting new QR.")
			go m.resetSessionForQR()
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
		m.logs.Add("info", "Waiting for QR code scan...")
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

var nonDigitRe = regexp.MustCompile(`[+\s\-().]+`)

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

func (m *BridgeManager) sendMediaBytes(recipient, message, filename, mimeType string, mediaData []byte) (bool, string) {
	m.mu.RLock()
	cli := m.client
	cc := m.cfg.DefaultCountryCode
	m.mu.RUnlock()

	if cli == nil || !cli.IsConnected() || !cli.IsLoggedIn() {
		return false, "Not connected to WhatsApp"
	}

	target := sanitizeRecipient(recipient, cc)
	if target == "" {
		return false, "Recipient is empty"
	}

	var recipientJID types.JID
	var err error
	if strings.Contains(target, "@") {
		recipientJID, err = types.ParseJID(target)
		if err != nil {
			return false, fmt.Sprintf("Invalid JID: %v", err)
		}
	} else {
		recipientJID = types.JID{User: target, Server: "s.whatsapp.net"}
	}

	msg := &waProto.Message{}
	if len(mediaData) > 0 {
		cleanName := filepath.Base(strings.ReplaceAll(strings.TrimSpace(filename), "\\", "/"))
		if cleanName == "." || cleanName == "/" || cleanName == "" {
			cleanName = "archivo"
		}
		ext := strings.ToLower(filepath.Ext(cleanName))
		if mimeType == "" {
			mimeType = mime.TypeByExtension(ext)
		}
		baseMime := strings.ToLower(strings.TrimSpace(strings.Split(mimeType, ";")[0]))

		var waType whatsmeow.MediaType
		switch {
		case ext == ".jpg" || ext == ".jpeg" || baseMime == "image/jpeg":
			waType, baseMime = whatsmeow.MediaImage, "image/jpeg"
		case ext == ".png" || baseMime == "image/png":
			waType, baseMime = whatsmeow.MediaImage, "image/png"
		case ext == ".webp" || baseMime == "image/webp":
			waType, baseMime = whatsmeow.MediaImage, "image/webp"
		case ext == ".gif" || baseMime == "image/gif":
			waType, baseMime = whatsmeow.MediaImage, "image/gif"
		case ext == ".mp4" || baseMime == "video/mp4":
			waType, baseMime = whatsmeow.MediaVideo, "video/mp4"
		case ext == ".ogg" || baseMime == "audio/ogg":
			waType, baseMime = whatsmeow.MediaAudio, "audio/ogg; codecs=opus"
		default:
			waType = whatsmeow.MediaDocument
			if ext == ".pdf" || baseMime == "" {
				if ext == ".pdf" {
					baseMime = "application/pdf"
				} else {
					baseMime = "application/octet-stream"
				}
			}
		}

		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		resp, err := cli.Upload(ctx, mediaData, waType)
		cancel()
		if err != nil {
			return false, fmt.Sprintf("Media upload failed: %v", err)
		}

		switch waType {
		case whatsmeow.MediaImage:
			msg.ImageMessage = &waProto.ImageMessage{
				Caption:       proto.String(message),
				Mimetype:      proto.String(baseMime),
				URL:           &resp.URL,
				DirectPath:    &resp.DirectPath,
				MediaKey:      resp.MediaKey,
				FileEncSHA256: resp.FileEncSHA256,
				FileSHA256:    resp.FileSHA256,
				FileLength:    &resp.FileLength,
			}
		case whatsmeow.MediaVideo:
			msg.VideoMessage = &waProto.VideoMessage{
				Caption:       proto.String(message),
				Mimetype:      proto.String(baseMime),
				URL:           &resp.URL,
				DirectPath:    &resp.DirectPath,
				MediaKey:      resp.MediaKey,
				FileEncSHA256: resp.FileEncSHA256,
				FileSHA256:    resp.FileSHA256,
				FileLength:    &resp.FileLength,
			}
		case whatsmeow.MediaAudio:
			secs, wf := analyzeOggLight(mediaData)
			msg.AudioMessage = &waProto.AudioMessage{
				Mimetype:      proto.String(baseMime),
				URL:           &resp.URL,
				DirectPath:    &resp.DirectPath,
				MediaKey:      resp.MediaKey,
				FileEncSHA256: resp.FileEncSHA256,
				FileSHA256:    resp.FileSHA256,
				FileLength:    &resp.FileLength,
				Seconds:       proto.Uint32(secs),
				PTT:           proto.Bool(true),
				Waveform:      wf,
			}
		default:
			msg.DocumentMessage = &waProto.DocumentMessage{
				Title:         proto.String(cleanName),
				FileName:      proto.String(cleanName),
				Caption:       proto.String(message),
				Mimetype:      proto.String(baseMime),
				URL:           &resp.URL,
				DirectPath:    &resp.DirectPath,
				MediaKey:      resp.MediaKey,
				FileEncSHA256: resp.FileEncSHA256,
				FileSHA256:    resp.FileSHA256,
				FileLength:    &resp.FileLength,
			}
		}
	} else {
		msg.Conversation = proto.String(message)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	_, err = cli.SendMessage(ctx, recipientJID, msg)
	cancel()
	if err != nil {
		return false, fmt.Sprintf("SendMessage failed: %v", err)
	}

	m.mu.Lock()
	m.messagesSent++
	m.mu.Unlock()
	m.logs.Add("info", fmt.Sprintf("Sent message to %s (media=%v)", target, len(mediaData) > 0))
	return true, fmt.Sprintf("Message sent to %s", target)
}

func analyzeOggLight(oggData []byte) (uint32, []byte) {
	waveform := make([]byte, 64)
	for i := range waveform {
		pos := float64(i) / 64.0
		val := 35.0*math.Sin(pos*math.Pi*8) + 30.0 + float64((i*17)%30)
		if val > 100 {
			val = 100
		}
		waveform[i] = byte(val)
	}
	if len(oggData) > 4 && string(oggData[:4]) == "OggS" {
		// Rough fallback duration (~16kbps Opus)
		sec := uint32(len(oggData) / 2000)
		if sec < 1 {
			sec = 5
		}
		return sec, waveform
	}
	return 15, waveform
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

func (m *BridgeManager) checkAPIKey(r *http.Request) bool {
	m.mu.RLock()
	key := strings.TrimSpace(m.cfg.APIKey)
	m.mu.RUnlock()
	if key == "" {
		return true
	}
	if r.Header.Get("X-API-Key") == key {
		return true
	}
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(auth), "bearer ") && strings.TrimSpace(auth[7:]) == key {
		return true
	}
	return false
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
		})
	})

	mux.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) {
		conn := m.IsConnected()
		m.mu.RLock()
		st := m.state
		jid := m.jid
		qrPend := m.qrCode != "" && !conn
		lastErr := m.lastError
		port := m.cfg.APIPort
		sent := m.messagesSent
		mode := "desktop"
		if m.haManaged {
			mode = "ha_addon"
		}
		uptime := int(time.Since(m.startedAt).Seconds())
		m.mu.RUnlock()

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ok":            true,
			"connected":     conn,
			"bridge":        conn,
			"qr_pending":    qrPend,
			"state":         st,
			"jid":           jid,
			"last_error":    lastErr,
			"api_port":      port,
			"lan_ips":       getLANIPs(),
			"uptime_sec":    uptime,
			"messages_sent": sent,
			"mode":          mode,
		})
	})

	serveQR := func(w http.ResponseWriter, r *http.Request) {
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
	mux.HandleFunc("/qr.png", serveQR)
	mux.HandleFunc("/api/qr.png", serveQR)

	mux.HandleFunc("/api/logs", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "lines": m.logs.Snapshot()})
	})

	mux.HandleFunc("/api/config", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			m.mu.RLock()
			c := m.cfg
			ha := m.haManaged
			m.mu.RUnlock()
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"api_port":             c.APIPort,
				"bind_host":            c.BindHost,
				"store_dir":            c.StoreDir,
				"allow_cors":           c.AllowCORS,
				"default_country_code": c.DefaultCountryCode,
				"log_level":            c.LogLevel,
				"auto_reconnect":       c.AutoReconnect,
				"has_api_key":          strings.TrimSpace(c.APIKey) != "",
				"ha_managed":           ha,
			})
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !m.checkAPIKey(r) {
			writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"ok": false, "details": "Invalid API Key"})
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
		if v, ok := req["api_key"].(string); ok {
			updated.APIKey = strings.TrimSpace(v)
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
		go m.resetSessionForQR()
		writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true})
	})

	mux.HandleFunc("/api/ha-send", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !m.checkAPIKey(r) {
			writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"ok": false, "details": "Invalid or missing API Key"})
			return
		}
		var req struct {
			Recipient string `json:"recipient"`
			Message   string `json:"message"`
			MediaURL  string `json:"media_url"`
			Filename  string `json:"filename"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "Invalid JSON body"})
			return
		}
		if strings.TrimSpace(req.Recipient) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "recipient is required"})
			return
		}
		if strings.TrimSpace(req.Message) == "" && strings.TrimSpace(req.MediaURL) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "message or media_url is required"})
			return
		}

		var mediaBytes []byte
		var mimeType string
		filename := strings.TrimSpace(req.Filename)

		if rawURL := strings.TrimSpace(req.MediaURL); rawURL != "" {
			u, err := url.Parse(rawURL)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "Invalid media_url"})
				return
			}
			hc := &http.Client{
				Timeout:   60 * time.Second,
				Transport: &http.Transport{Proxy: nil},
			}
			resp, err := hc.Get(rawURL)
			if err != nil {
				writeJSON(w, http.StatusBadGateway, map[string]interface{}{"ok": false, "details": fmt.Sprintf("Failed to download media_url: %v", err)})
				return
			}
			defer resp.Body.Close()
			if resp.StatusCode < 200 || resp.StatusCode >= 300 {
				writeJSON(w, http.StatusBadGateway, map[string]interface{}{"ok": false, "details": fmt.Sprintf("media_url returned HTTP %d", resp.StatusCode)})
				return
			}
			data, err := io.ReadAll(io.LimitReader(resp.Body, maxDownloadBytes+1))
			if err != nil {
				writeJSON(w, http.StatusBadGateway, map[string]interface{}{"ok": false, "details": fmt.Sprintf("Failed reading media_url: %v", err)})
				return
			}
			if len(data) > maxDownloadBytes {
				writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "media_url exceeds 50MB limit"})
				return
			}
			mediaBytes = data
			mimeType = resp.Header.Get("Content-Type")
			if filename == "" {
				filename = filepath.Base(u.Path)
			}
		}

		ok, info := m.sendMediaBytes(req.Recipient, req.Message, filename, mimeType, mediaBytes)
		if !ok {
			writeJSON(w, http.StatusBadGateway, map[string]interface{}{"ok": false, "details": info})
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ok": true,
			"details": map[string]interface{}{
				"message":    info,
				"media_sent": len(mediaBytes) > 0,
				"filename":   filename,
				"bytes":      len(mediaBytes),
			},
		})
	})

	mux.HandleFunc("/api/send", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !m.checkAPIKey(r) {
			writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"success": false, "message": "Unauthorized"})
			return
		}
		var req struct {
			Recipient string `json:"recipient"`
			Message   string `json:"message"`
			MediaPath string `json:"media_path,omitempty"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid JSON", http.StatusBadRequest)
			return
		}
		var mediaBytes []byte
		var filename string
		if strings.TrimSpace(req.MediaPath) != "" {
			data, err := os.ReadFile(req.MediaPath)
			if err != nil {
				writeJSON(w, http.StatusOK, map[string]interface{}{"success": false, "message": err.Error()})
				return
			}
			mediaBytes = data
			filename = filepath.Base(strings.ReplaceAll(req.MediaPath, "\\", "/"))
		}
		ok, info := m.sendMediaBytes(req.Recipient, req.Message, filename, "", mediaBytes)
		writeJSON(w, http.StatusOK, map[string]interface{}{"success": ok, "message": info})
	})

	return m.withCORS(mux)
}

// Keep unused imports clean if needed
var _ = bytes.Compare
var _ = binary.LittleEndian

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

	storeDir := cfg.StoreDir
	if *storeFlag != "" {
		storeDir = *storeFlag
	}
	if storeDir == "" {
		storeDir = "./store"
	}

	mgr := NewBridgeManager(cfg, *cfgFlag, haManaged, storeDir)
	mgr.logs.Add("info", fmt.Sprintf("Starting WhatsApp Bridge Studio (port=%d, ha=%v, store=%s)", cfg.APIPort, haManaged, storeDir))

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
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
	mgr.mu.RLock()
	cli := mgr.client
	mgr.mu.RUnlock()
	if cli != nil {
		cli.Disconnect()
	}
}

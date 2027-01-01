package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	waE2E "go.mau.fi/whatsmeow/proto/waE2E"
	waSyncAction "go.mau.fi/whatsmeow/proto/waSyncAction"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func TestCheckAPIKeyAndIngressSecurity(t *testing.T) {
	// 1. require_api_key=false with empty key allows LAN requests
	cfgOpen := defaultConfig()
	if err := validateConfig(&cfgOpen); err != nil {
		t.Fatalf("expected open default config to validate, got %v", err)
	}
	mgrOpen := NewBridgeManager(cfgOpen, "", true, t.TempDir(), nil)
	reqOpen := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	reqOpen.RemoteAddr = "192.168.1.50:1234"
	if !mgrOpen.checkAPIKey(reqOpen, false) {
		t.Fatalf("expected open config to allow request")
	}

	// 2. require_api_key=true with key < 16 chars fails validateConfig
	cfgShort := defaultConfig()
	cfgShort.RequireAPIKey = true
	cfgShort.APIKey = "too-short-123"
	if err := validateConfig(&cfgShort); err == nil {
		t.Fatalf("expected validateConfig error for api_key shorter than 16 chars")
	}

	// 3. Valid key checks: Bearer, X-API-Key, Ingress real IP vs forged X-Ingress-Path
	secret := "0123456789abcdef0123456789abcdef"
	cfgSec := defaultConfig()
	cfgSec.RequireAPIKey = true
	cfgSec.APIKey = secret
	if err := validateConfig(&cfgSec); err != nil {
		t.Fatalf("expected valid secret config, got %v", err)
	}
	mgr := NewBridgeManager(cfgSec, "", true, t.TempDir(), nil)
	handler := mgr.buildMux()

	// Bearer valid
	rBearer := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	rBearer.RemoteAddr = "192.168.1.50:1234"
	rBearer.Header.Set("Authorization", "Bearer "+secret)
	if !mgr.checkAPIKey(rBearer, false) {
		t.Fatalf("expected valid Bearer token to pass")
	}

	// X-API-Key valid
	rHeader := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	rHeader.RemoteAddr = "192.168.1.50:1234"
	rHeader.Header.Set("X-API-Key", secret)
	if !mgr.checkAPIKey(rHeader, false) {
		t.Fatalf("expected valid X-API-Key to pass")
	}

	// Trusted HA Supervisor Ingress IP passes without key
	rIngress := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	rIngress.RemoteAddr = "172.30.32.2:45123"
	if !mgr.checkAPIKey(rIngress, false) {
		t.Fatalf("expected trusted Supervisor Ingress IP to pass")
	}

	// Forged X-Ingress-Path from non-Supervisor LAN IP MUST be rejected with 401
	rSpoof := httptest.NewRequest(http.MethodGet, "/api/logs", nil)
	rSpoof.RemoteAddr = "192.168.1.50:1234"
	rSpoof.Header.Set("X-Ingress-Path", "/api/hassio_ingress/fake")
	wSpoof := httptest.NewRecorder()
	handler.ServeHTTP(wSpoof, rSpoof)
	if wSpoof.Code != http.StatusUnauthorized {
		t.Fatalf("expected HTTP 401 on spoofed X-Ingress-Path, got %d", wSpoof.Code)
	}

	// /health remains public (v1.0 backward compatibility)
	rHealth := httptest.NewRequest(http.MethodGet, "/health", nil)
	rHealth.RemoteAddr = "192.168.1.50:1234"
	wHealth := httptest.NewRecorder()
	handler.ServeHTTP(wHealth, rHealth)
	if wHealth.Code != http.StatusOK {
		t.Fatalf("expected /health HTTP 200, got %d", wHealth.Code)
	}
}

func TestValidateMediaPathAndConfig(t *testing.T) {
	p, err := validateLocalMediaPath("/media/whatsapp/foto.jpg", "/media/whatsapp", "/data/store", true)
	if err != nil {
		t.Fatalf("expected /media/whatsapp/foto.jpg to be allowed, got %v", err)
	}
	if !strings.Contains(filepath.ToSlash(p), "foto.jpg") {
		t.Fatalf("unexpected resolved path: %s", p)
	}

	blocked := []string{
		"/etc/passwd",
		"/data/options.json",
		"/data/store/whatsapp.db",
		"/media/../etc/passwd",
		"/data/store/bridge_meta.db",
	}
	for _, b := range blocked {
		if _, err := validateLocalMediaPath(b, "/media/whatsapp", "/data/store", true); err == nil {
			t.Fatalf("expected %q to be blocked", b)
		}
	}

	cfgBad := defaultConfig()
	cfgBad.MediaDownloadPath = "/config/www/wa"
	if err := validateConfig(&cfgBad); err == nil {
		t.Fatalf("expected validateConfig to reject media_download_path under /config/www")
	}

	cfgHookOK := defaultConfig()
	cfgHookOK.WebhookURL = ""
	if err := validateConfig(&cfgHookOK); err != nil {
		t.Fatalf("expected empty webhook_url to pass, got %v", err)
	}
	cfgHookOK.WebhookURL = "https://example.com/hook"
	if err := validateConfig(&cfgHookOK); err != nil {
		t.Fatalf("expected valid https webhook_url to pass, got %v", err)
	}
	cfgHookBad := defaultConfig()
	cfgHookBad.WebhookURL = "ftp://bad"
	if err := validateConfig(&cfgHookBad); err == nil {
		t.Fatalf("expected ftp://bad webhook_url to fail validateConfig")
	}
}

func TestMetaStorePollResolutionAndEvents(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "bridge_meta.db")
	ms, err := OpenMetaStore(dbPath)
	if err != nil {
		t.Fatalf("OpenMetaStore failed: %v", err)
	}
	defer ms.Close()

	opts := []string{"Activar sirena", "Ignorar"}
	actions := []string{"SIREN_ON", "IGNORE"}
	if err := ms.SavePoll("MSG_POLL_1", "default", "59899000111@s.whatsapp.net", "¿Alarma?", opts, actions); err != nil {
		t.Fatalf("SavePoll failed: %v", err)
	}

	sp, err := ms.GetPoll("MSG_POLL_1")
	if err != nil {
		t.Fatalf("GetPoll failed: %v", err)
	}

	h0 := sha256.Sum256([]byte("Activar sirena"))
	names, actIDs := ResolvePollHashes(sp, [][]byte{h0[:]})
	if len(names) != 1 || names[0] != "Activar sirena" {
		t.Fatalf("unexpected resolved option names: %#v", names)
	}
	if len(actIDs) != 1 || actIDs[0] != "SIREN_ON" {
		t.Fatalf("unexpected resolved action IDs: %#v", actIDs)
	}

	if err := ms.RecordEvent("default", "message_received", map[string]interface{}{"body": "hola"}); err != nil {
		t.Fatalf("RecordEvent failed: %v", err)
	}
	evs, err := ms.ListRecentEvents(10)
	if err != nil || len(evs) != 1 || evs[0].EventType != "message_received" {
		t.Fatalf("unexpected events list: %#v (err=%v)", evs, err)
	}
}

func TestAnalyzeOggOpusGranuleDuration(t *testing.T) {
	// Synthetic OggS page with granule_position = 48000 * 12 (12 seconds @ 48 kHz)
	buf := make([]byte, 32)
	copy(buf[0:4], []byte("OggS"))
	binary.LittleEndian.PutUint64(buf[6:14], 48000*12)
	buf[26] = 1 // 1 segment
	buf[27] = 4 // 4-byte body

	secs, wf := analyzeOggOpus(buf)
	if secs != 12 {
		t.Fatalf("expected 12 seconds, got %d", secs)
	}
	if len(wf) != 64 {
		t.Fatalf("expected 64-byte waveform, got %d", len(wf))
	}
}

func TestWebSocketAuthBroadcastAndRPC(t *testing.T) {
	secret := "ws-secret-token-at-least-16-chars"
	cfg := defaultConfig()
	cfg.RequireAPIKey = true
	cfg.APIKey = secret
	mgr := NewBridgeManager(cfg, "", false, t.TempDir(), nil)
	defer mgr.Close()

	ts := httptest.NewServer(mgr.buildMux())
	defer ts.Close()

	// 1. Unauthenticated HTTP request to /api/ws returns 401
	resp, err := http.Get(ts.URL + "/api/ws")
	if err != nil {
		t.Fatalf("http get failed: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", resp.StatusCode)
	}

	// 2. Authenticated WebSocket connects and receives initial status
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/api/ws"
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{
		HTTPHeader: http.Header{"Authorization": []string{"Bearer " + secret}},
	})
	if err != nil {
		t.Fatalf("websocket dial failed: %v", err)
	}
	defer conn.CloseNow()

	_, firstMsg, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("failed reading initial ws message: %v", err)
	}
	var env WSEnvelope
	if err := json.Unmarshal(firstMsg, &env); err != nil {
		t.Fatalf("invalid ws envelope json: %v", err)
	}
	if env.V != 1 || env.Type != "status" || env.AccountID != "default" {
		t.Fatalf("unexpected initial envelope: %+v", env)
	}

	// 3. Hub broadcast reaches connected client
	mgr.hub.Broadcast("message_received", "default", map[string]string{"body": "test-ws"})
	_, bMsg, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("failed reading broadcast message: %v", err)
	}
	var envB WSEnvelope
	_ = json.Unmarshal(bMsg, &envB)
	if envB.Type != "message_received" {
		t.Fatalf("expected message_received event, got %s", envB.Type)
	}

	// 4. RPC ping responds properly
	rpcReq, _ := json.Marshal(WSRPCRequest{RequestID: "req-1", Action: "ping"})
	if err := conn.Write(ctx, websocket.MessageText, rpcReq); err != nil {
		t.Fatalf("ws write failed: %v", err)
	}
	_, rMsg, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("ws read rpc response failed: %v", err)
	}
	var rpcResp WSRPCResponse
	_ = json.Unmarshal(rMsg, &rpcResp)
	if rpcResp.RequestID != "req-1" || !rpcResp.OK || rpcResp.Type != "response" {
		t.Fatalf("unexpected rpc response: %+v", rpcResp)
	}
}

func TestShouldProcessIncomingFilters(t *testing.T) {
	if shouldProcessIncoming(IncomingFilterMeta{Mode: "disabled", SenderPhone: "59899111222"}) {
		t.Fatalf("disabled mode must reject all")
	}
	if shouldProcessIncoming(IncomingFilterMeta{Mode: "groups_only", IsGroup: false, SenderPhone: "59899111222"}) {
		t.Fatalf("groups_only must reject DM")
	}
	if !shouldProcessIncoming(IncomingFilterMeta{Mode: "groups_only", IsGroup: true, GroupID: "120363001", ChatName: "Familia", AllowedGroups: []string{"familia"}}) {
		t.Fatalf("groups_only with case-insensitive allowed_groups must pass")
	}
	if !shouldProcessIncoming(IncomingFilterMeta{Mode: "numbers_only", DefaultCC: "598", SenderPhone: "59899111222", AllowedNumbers: []string{"099111222"}}) {
		t.Fatalf("numbers_only with normalized local number must pass")
	}
	if shouldProcessIncoming(IncomingFilterMeta{Mode: "numbers_only", IsGroup: true, DefaultCC: "598", SenderPhone: "59899111222", AllowedNumbers: []string{"59899111222"}}) {
		t.Fatalf("numbers_only must ignore group chats")
	}
	if shouldProcessIncoming(IncomingFilterMeta{Mode: "all", IsFromMe: true, IsGroup: true, DetectOwnMessages: false}) {
		t.Fatalf("own messages must be ignored when detect_own_messages is false")
	}
	if !shouldProcessIncoming(IncomingFilterMeta{Mode: "all", IsFromMe: true, IsGroup: true, DetectOwnMessages: true}) {
		t.Fatalf("own group messages must pass when detect_own_messages is true")
	}
	if shouldProcessIncoming(IncomingFilterMeta{Mode: "all", IsBroadcast: true, SenderPhone: "59899111222"}) {
		t.Fatalf("status@broadcast must be ignored")
	}
}

func TestMultiAccountRegistryAndOpenAPI(t *testing.T) {
	storeDir := t.TempDir()
	meta, err := OpenMetaStore(filepath.Join(storeDir, "bridge_meta.db"))
	if err != nil {
		t.Fatalf("OpenMetaStore failed: %v", err)
	}
	cfg := defaultConfig()
	reg, err := NewAccountRegistry(cfg, "", false, storeDir, meta)
	if err != nil {
		t.Fatalf("NewAccountRegistry failed: %v", err)
	}
	defer reg.CloseAll()

	handler := reg.buildMux()

	// 1. Create secondary account 'work' without connecting external WhatsApp socket
	bodyCreate := bytes.NewBufferString(`{"id":"work","label":"Work Phone","auto_connect":false}`)
	reqCreate := httptest.NewRequest(http.MethodPost, "/api/accounts", bodyCreate)
	wCreate := httptest.NewRecorder()
	handler.ServeHTTP(wCreate, reqCreate)
	if wCreate.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating 'work', got %d: %s", wCreate.Code, wCreate.Body.String())
	}

	// 2. List accounts returns default + work
	reqList := httptest.NewRequest(http.MethodGet, "/api/accounts", nil)
	wList := httptest.NewRecorder()
	handler.ServeHTTP(wList, reqList)
	var listResp struct {
		OK       bool             `json:"ok"`
		Accounts []AccountSummary `json:"accounts"`
	}
	_ = json.Unmarshal(wList.Body.Bytes(), &listResp)
	if len(listResp.Accounts) != 2 {
		t.Fatalf("expected 2 accounts, got %d", len(listResp.Accounts))
	}

	// 3. Status routing by X-Account-ID resolves 'work'
	reqSt := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	reqSt.Header.Set("X-Account-ID", "work")
	wSt := httptest.NewRecorder()
	handler.ServeHTTP(wSt, reqSt)
	var stBody map[string]interface{}
	_ = json.Unmarshal(wSt.Body.Bytes(), &stBody)
	if stBody["account_id"] != "work" {
		t.Fatalf("expected account_id 'work', got %v", stBody["account_id"])
	}

	// 4. Cannot delete 'default' -> 400
	reqDelDef := httptest.NewRequest(http.MethodDelete, "/api/accounts/default", nil)
	wDelDef := httptest.NewRecorder()
	handler.ServeHTTP(wDelDef, reqDelDef)
	if wDelDef.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 deleting default, got %d", wDelDef.Code)
	}

	// 5. Delete 'work' -> 200
	reqDelWork := httptest.NewRequest(http.MethodDelete, "/api/accounts/work", nil)
	wDelWork := httptest.NewRecorder()
	handler.ServeHTTP(wDelWork, reqDelWork)
	if wDelWork.Code != http.StatusOK {
		t.Fatalf("expected 200 deleting work, got %d", wDelWork.Code)
	}

	// 6. OpenAPI 3.0.3 spec returns valid schema with multi-account & messaging paths
	reqOA := httptest.NewRequest(http.MethodGet, "/api/openapi.json", nil)
	wOA := httptest.NewRecorder()
	handler.ServeHTTP(wOA, reqOA)
	if wOA.Code != http.StatusOK {
		t.Fatalf("expected 200 for /api/openapi.json, got %d", wOA.Code)
	}
	var spec map[string]interface{}
	_ = json.Unmarshal(wOA.Body.Bytes(), &spec)
	if spec["openapi"] != "3.0.3" {
		t.Fatalf("expected openapi 3.0.3, got %v", spec["openapi"])
	}
	paths, _ := spec["paths"].(map[string]interface{})
	for _, must := range []string{"/health", "/api/accounts", "/api/ha-send", "/api/poll", "/api/presence", "/api/chats", "/api/ws"} {
		if _, ok := paths[must]; !ok {
			t.Fatalf("missing OpenAPI path %s", must)
		}
	}
}

func TestApplyEnvOverridesAndStandaloneConfig(t *testing.T) {
	t.Setenv("WA_API_PORT", "9876")
	t.Setenv("WA_API_KEY", "0123456789abcdef0123456789abcdef")
	t.Setenv("WA_REQUIRE_API_KEY", "true")
	t.Setenv("WA_DEFAULT_COUNTRY_CODE", "+54")
	t.Setenv("WA_ALLOWED_NUMBERS", "15550199999, 15550198888")
	t.Setenv("WA_TYPING_SIMULATION", "true")
	t.Setenv("WA_BROADCAST_DELAY_MS", "2200")

	cfg := defaultConfig()
	if cfg.RequireAPIKey || cfg.APIKey != "" {
		t.Fatalf("default config must keep open LAN compatibility (require_api_key=false, api_key='')")
	}

	applyEnvOverrides(&cfg)
	if err := validateConfig(&cfg); err != nil {
		t.Fatalf("expected env-overridden config to validate, got %v", err)
	}
	if cfg.APIPort != 9876 || cfg.DefaultCountryCode != "54" || !cfg.TypingSimulation || cfg.BroadcastDelayMs != 2200 {
		t.Fatalf("unexpected env override values: %+v", cfg)
	}
	if len(cfg.AllowedNumbers) != 2 || cfg.AllowedNumbers[0] != "15550199999" || cfg.AllowedNumbers[1] != "15550198888" {
		t.Fatalf("unexpected allowed numbers from env: %#v", cfg.AllowedNumbers)
	}
}

func TestBuildContextInfoExpirationAndPresenceEndpoint(t *testing.T) {
	if ci := buildContextInfo(nil, "", "", "598", nil, 0); ci != nil {
		t.Fatalf("expected nil ContextInfo when mentions, reply, and expiration are all empty")
	}

	ciExp := buildContextInfo(nil, "", "", "598", nil, 86400)
	if ciExp == nil || ciExp.GetExpiration() != 86400 {
		t.Fatalf("expected ContextInfo.Expiration=86400, got %#v", ciExp)
	}

	secret := "presence-secret-at-least-16-chars"
	cfg := defaultConfig()
	cfg.RequireAPIKey = true
	cfg.APIKey = secret
	mgr := NewBridgeManager(cfg, "", false, t.TempDir(), nil)
	defer mgr.Close()

	handler := mgr.buildMux()

	// Unauthenticated request rejected
	reqUnauth := httptest.NewRequest(http.MethodPost, "/api/presence", bytes.NewBufferString(`{"state":"available"}`))
	wUnauth := httptest.NewRecorder()
	handler.ServeHTTP(wUnauth, reqUnauth)
	if wUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without API key, got %d", wUnauth.Code)
	}

	// Invalid presence state -> 400
	reqBad := httptest.NewRequest(http.MethodPost, "/api/presence", bytes.NewBufferString(`{"state":"dancing"}`))
	reqBad.Header.Set("X-API-Key", secret)
	wBad := httptest.NewRecorder()
	handler.ServeHTTP(wBad, reqBad)
	if wBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid presence state, got %d", wBad.Code)
	}

	// Valid presence state while WA disconnected -> 502
	reqDisc := httptest.NewRequest(http.MethodPost, "/api/presence", bytes.NewBufferString(`{"recipient":"15550199999","state":"recording"}`))
	reqDisc.Header.Set("X-API-Key", secret)
	wDisc := httptest.NewRecorder()
	handler.ServeHTTP(wDisc, reqDisc)
	if wDisc.Code != http.StatusBadGateway {
		t.Fatalf("expected 502 when WhatsApp is disconnected, got %d", wDisc.Code)
	}
}

func TestMetaStoreChatsMessagesAndMediaEndpoints(t *testing.T) {
	storeDir := t.TempDir()
	mediaDir := filepath.Join(storeDir, "media")
	if err := os.MkdirAll(mediaDir, 0755); err != nil {
		t.Fatalf("mkdir media: %v", err)
	}
	imgPath := filepath.Join(mediaDir, "photo.png")
	if err := os.WriteFile(imgPath, []byte("\x89PNG\r\n\x1a\nfake"), 0644); err != nil {
		t.Fatalf("write media: %v", err)
	}

	ms, err := OpenMetaStore(filepath.Join(storeDir, "bridge_meta.db"))
	if err != nil {
		t.Fatalf("OpenMetaStore failed: %v", err)
	}

	chatJID := "15550199999@s.whatsapp.net"
	if err := ms.UpsertChatMessage(StoredChatMessage{
		AccountID:     "default",
		MessageID:     "MSG_IN_1",
		ChatJID:       chatJID,
		Sender:        "15550199999",
		SenderName:    "Tester",
		Body:          "Hello Home Assistant",
		MsgType:       "image",
		FromMe:        false,
		Timestamp:     1000,
		HasMedia:      true,
		MediaPath:     imgPath,
		MediaFilename: "photo.png",
		MediaMimetype: "image/png",
	}); err != nil {
		t.Fatalf("UpsertChatMessage inbound failed: %v", err)
	}
	if err := ms.UpsertChatMessage(StoredChatMessage{
		AccountID: "default",
		MessageID: "MSG_OUT_2",
		ChatJID:   chatJID,
		Body:      "Ack",
		MsgType:   "text",
		FromMe:    true,
		Timestamp: 1005,
	}); err != nil {
		t.Fatalf("UpsertChatMessage outbound failed: %v", err)
	}
	if err := ms.RecordReaction("default", chatJID, "MSG_IN_1", "15550199999", "👍"); err != nil {
		t.Fatalf("RecordReaction failed: %v", err)
	}

	cfg := defaultConfig()
	cfg.MediaDownloadPath = mediaDir
	mgr := NewBridgeManager(cfg, "", false, storeDir, ms)
	defer mgr.Close()
	handler := mgr.buildMux()

	// 1. List chats
	wChats := httptest.NewRecorder()
	handler.ServeHTTP(wChats, httptest.NewRequest(http.MethodGet, "/api/chats", nil))
	if wChats.Code != http.StatusOK || !strings.Contains(wChats.Body.String(), "MSG_IN_1") && !strings.Contains(wChats.Body.String(), chatJID) {
		t.Fatalf("unexpected /api/chats response %d: %s", wChats.Code, wChats.Body.String())
	}

	// 2. List messages in ascending chronological order with reactions
	wMsgs := httptest.NewRecorder()
	handler.ServeHTTP(wMsgs, httptest.NewRequest(http.MethodGet, "/api/chats/"+chatJID+"/messages", nil))
	if wMsgs.Code != http.StatusOK {
		t.Fatalf("expected 200 for messages, got %d", wMsgs.Code)
	}
	var msgsResp struct {
		OK       bool                `json:"ok"`
		Messages []StoredChatMessage `json:"messages"`
	}
	_ = json.Unmarshal(wMsgs.Body.Bytes(), &msgsResp)
	if len(msgsResp.Messages) != 2 || msgsResp.Messages[0].MessageID != "MSG_IN_1" || msgsResp.Messages[1].MessageID != "MSG_OUT_2" {
		t.Fatalf("unexpected chronological messages: %+v", msgsResp.Messages)
	}
	if msgsResp.Messages[0].Reactions["15550199999"] != "👍" {
		t.Fatalf("expected reaction preserved, got %+v", msgsResp.Messages[0].Reactions)
	}

	// 3. Mark chat read resets unread_count
	wRead := httptest.NewRecorder()
	handler.ServeHTTP(wRead, httptest.NewRequest(http.MethodPost, "/api/chats/"+chatJID+"/read", nil))
	if wRead.Code != http.StatusOK {
		t.Fatalf("expected 200 on mark read, got %d", wRead.Code)
	}
	chatsAfter, _ := ms.ListChats("default", 10)
	if len(chatsAfter) != 1 || chatsAfter[0].UnreadCount != 0 {
		t.Fatalf("expected unread_count=0 after read, got %+v", chatsAfter)
	}

	// 4. Media endpoint streams allowed file and decodeBase64Media handles data URI
	wMedia := httptest.NewRecorder()
	handler.ServeHTTP(wMedia, httptest.NewRequest(http.MethodGet, "/api/media/MSG_IN_1", nil))
	if wMedia.Code != http.StatusOK || !strings.Contains(wMedia.Header().Get("Content-Type"), "image/png") {
		t.Fatalf("unexpected /api/media response %d ct=%s", wMedia.Code, wMedia.Header().Get("Content-Type"))
	}

	rawDec, decMime, err := decodeBase64Media("data:image/png;base64,iVBORw0KGgo=", 1024*1024)
	if err != nil || len(rawDec) == 0 || decMime != "image/png" {
		t.Fatalf("decodeBase64Media failed: len=%d mime=%s err=%v", len(rawDec), decMime, err)
	}

	// 5. Ingress root UI includes built-in Chats tab and /health remains public
	wUI := httptest.NewRecorder()
	handler.ServeHTTP(wUI, httptest.NewRequest(http.MethodGet, "/", nil))
	if wUI.Code != http.StatusOK || !strings.Contains(wUI.Body.String(), `id="tab-chats"`) {
		t.Fatalf("expected embedded UI with tab-chats, got status %d", wUI.Code)
	}
	wHealth := httptest.NewRecorder()
	handler.ServeHTTP(wHealth, httptest.NewRequest(http.MethodGet, "/health", nil))
	if wHealth.Code != http.StatusOK {
		t.Fatalf("expected /health 200 without auth, got %d", wHealth.Code)
	}
}

func TestChatListsPinnedAndArchivedMetaStoreAndAPI(t *testing.T) {
	storeDir := t.TempDir()
	ms, err := OpenMetaStore(filepath.Join(storeDir, "bridge_meta.db"))
	if err != nil {
		t.Fatalf("OpenMetaStore failed: %v", err)
	}

	dmJID := "15550191111@s.whatsapp.net"
	archJID := "15550192222@s.whatsapp.net"
	grpJID := "120363000111@g.us"

	_ = ms.UpsertChatMeta(StoredChat{AccountID: "default", ChatJID: dmJID, Name: "Alice", LastTS: 100})
	_ = ms.UpsertChatMeta(StoredChat{AccountID: "default", ChatJID: grpJID, Name: "Family", IsGroup: true, LastTS: 200})
	_ = ms.UpsertChatMeta(StoredChat{AccountID: "default", ChatJID: archJID, Name: "Old Chat", LastTS: 300, Archived: true})

	_ = ms.UpsertChatList(StoredChatList{
		AccountID:  "default",
		ListID:     "fav_1",
		Name:       "Favorites",
		ListType:   "FAVORITES",
		OrderIndex: 1,
		IsActive:   true,
	})
	_ = ms.SetChatListMember("default", "fav_1", dmJID, true)
	_ = ms.SetChatListMember("default", "fav_1", archJID, true)

	// Pinning dmJID should lift it above grpJID even with lower LastTS
	_ = ms.SetChatPinned("default", dmJID, true, 500)
	_ = ms.SetChatMuted("default", dmJID, -1)

	cfg := defaultConfig()
	mgr := NewBridgeManager(cfg, "", false, storeDir, ms)
	defer mgr.Close()
	handler := mgr.buildMux()

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/chats", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 from /api/chats, got %d", w.Code)
	}
	var resp struct {
		OK            bool             `json:"ok"`
		Chats         []StoredChat     `json:"chats"`
		Lists         []StoredChatList `json:"lists"`
		ArchivedCount int              `json:"archived_count"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if resp.ArchivedCount != 1 {
		t.Fatalf("expected archived_count=1, got %d", resp.ArchivedCount)
	}
	if len(resp.Chats) != 3 || resp.Chats[0].ChatJID != dmJID || !resp.Chats[0].Pinned || resp.Chats[0].MuteEndTime != -1 {
		t.Fatalf("expected pinned DM chat first, got %+v", resp.Chats)
	}
	if len(resp.Chats[0].ListIDs) != 1 || resp.Chats[0].ListIDs[0] != "fav_1" {
		t.Fatalf("expected dmJID to belong to fav_1, got %+v", resp.Chats[0].ListIDs)
	}
	// List count should include all members (both active and archived) so every member renders when filtering
	if len(resp.Lists) != 1 || resp.Lists[0].Count != 2 {
		t.Fatalf("expected 1 active list with total count=2, got %+v", resp.Lists)
	}

	// API unarchive & pin toggles
	wArch := httptest.NewRecorder()
	handler.ServeHTTP(wArch, httptest.NewRequest(http.MethodPost, "/api/chats/"+archJID+"/archive", bytes.NewBufferString(`{"archived":false}`)))
	if wArch.Code != http.StatusOK {
		t.Fatalf("expected 200 unarchiving, got %d", wArch.Code)
	}
	wPin := httptest.NewRecorder()
	handler.ServeHTTP(wPin, httptest.NewRequest(http.MethodPost, "/api/chats/"+dmJID+"/pin", bytes.NewBufferString(`{"pinned":false}`)))
	if wPin.Code != http.StatusOK {
		t.Fatalf("expected 200 unpinning, got %d", wPin.Code)
	}

	afterChats, _ := ms.ListChats("default", 10)
	if afterChats[0].ChatJID != archJID || afterChats[0].Archived {
		t.Fatalf("expected unarchived archJID (ts=300) first after unpinning dmJID, got %+v", afterChats)
	}

	// Verify millisecond normalization, ghost contact filtering, and strictly newest-first ordering
	if normalizeUnixSeconds(1700000000123) != 1700000000 {
		t.Fatalf("expected ms timestamp normalized to seconds")
	}
	zeroJID := "15550193333@s.whatsapp.net"
	_ = ms.UpsertChatMeta(StoredChat{AccountID: "default", ChatJID: zeroJID, Name: "Ghost Empty Contact", LastTS: 0})
	ordered, _ := ms.ListChats("default", 10)
	if len(ordered) != 3 || ordered[0].LastTS != 300 || ordered[1].LastTS != 200 || ordered[2].LastTS != 100 {
		t.Fatalf("expected empty ghost contact excluded and strict newest-first order (300,200,100), got %+v", ordered)
	}

	// Reopening MetaStore cleans up empty ghost contacts and preserves real activity
	_ = ms.Close()
	ms, err = OpenMetaStore(filepath.Join(storeDir, "bridge_meta.db"))
	if err != nil {
		t.Fatalf("reopen OpenMetaStore failed: %v", err)
	}
	defer ms.Close()
	if ms.CountArchivedChats("default") != 0 {
		t.Fatalf("expected 0 archived chats after unarchive")
	}
	_ = ms.UpsertChatMeta(StoredChat{AccountID: "default", ChatJID: "15550194444@s.whatsapp.net", Name: "Pending Note", LastMessage: "Draft", LastTS: 0})
	orderedWithNote, _ := ms.ListChats("default", 10)
	if len(orderedWithNote) != 4 || orderedWithNote[3].LastTS != 0 {
		t.Fatalf("expected non-empty LastTS=0 row sorted last after (300,200,100), got %+v", orderedWithNote)
	}
}

func TestResolveTargetGroupNameInRecipientAndContactsSeparation(t *testing.T) {
	storeDir := t.TempDir()
	ms, err := OpenMetaStore(filepath.Join(storeDir, "bridge_meta.db"))
	if err != nil {
		t.Fatalf("OpenMetaStore failed: %v", err)
	}
	defer ms.Close()

	cfg := defaultConfig()
	mgr := NewBridgeManager(cfg, "", false, storeDir, ms)
	defer mgr.Close()

	mgr.mu.Lock()
	mgr.groupsCache = []ChatSummary{
		{ID: "120363012345678901", JID: "120363012345678901@g.us", Name: "Hogar", Type: "group"},
	}
	mgr.groupsFetchedAt = time.Now()
	mgr.mu.Unlock()

	jid, targetStr, err := mgr.ResolveTarget(context.Background(), "hogar", "", "", "")
	if err != nil {
		t.Fatalf("expected group name inside recipient to resolve, got err: %v", err)
	}
	if jid.String() != "120363012345678901@g.us" || targetStr != "120363012345678901@g.us" {
		t.Fatalf("unexpected resolved JID=%s target=%s", jid.String(), targetStr)
	}

	if _, _, err := mgr.ResolveTarget(context.Background(), "NonExistentGroup", "", "", ""); err == nil {
		t.Fatalf("expected error for unknown group name in recipient")
	}

	// /api/chats must keep empty cached groups out of `chats` and expose them under `contacts`
	w := httptest.NewRecorder()
	mgr.buildMux().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/chats", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 from /api/chats, got %d", w.Code)
	}
	var resp struct {
		OK       bool         `json:"ok"`
		Chats    []StoredChat `json:"chats"`
		Contacts []StoredChat `json:"contacts"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if len(resp.Chats) != 0 {
		t.Fatalf("expected 0 active chats in timeline, got %+v", resp.Chats)
	}
	if len(resp.Contacts) != 1 || resp.Contacts[0].ChatJID != "120363012345678901@g.us" {
		t.Fatalf("expected cached group in contacts directory, got %+v", resp.Contacts)
	}
}

func TestAudioCacheMetaRangeAndOptionalFFmpeg(t *testing.T) {
	storeDir := t.TempDir()
	cfg := defaultConfig()

	// 1. effectiveMediaDir falls back to <storeDir>/media when media_download_path is empty or points inside /config/www
	gotDir := effectiveMediaDir(cfg, storeDir)
	wantDir := filepath.Join(storeDir, "media")
	if gotDir != wantDir {
		t.Fatalf("expected %s, got %s", wantDir, gotDir)
	}
	if safeFallback := effectiveMediaDir(AppConfig{MediaDownloadPath: "/config/www/private"}, storeDir); safeFallback != wantDir {
		t.Fatalf("expected /config/www media_download_path to fall back to %s, got %s", wantDir, safeFallback)
	}

	// 2. validateLocalMediaPath allows <storeDir>/media even with haManaged=true while blocking DB/config/outside/traversal
	voiceFile := filepath.Join(wantDir, "voice.ogg")
	if err := os.MkdirAll(wantDir, 0755); err != nil {
		t.Fatalf("mkdir wantDir: %v", err)
	}
	if err := os.WriteFile(voiceFile, []byte("OggSfakevoicebytes"), 0644); err != nil {
		t.Fatalf("write voiceFile: %v", err)
	}
	if _, err := validateLocalMediaPath(voiceFile, "", storeDir, true); err != nil {
		t.Fatalf("expected internal media cache allowed with haManaged=true, got %v", err)
	}
	for _, blocked := range []string{
		filepath.Join(storeDir, "whatsapp.db"),
		filepath.Join(storeDir, "bridge_meta.db"),
		"/etc/passwd",
		filepath.Join(wantDir, "..", "whatsapp.db"),
		filepath.Join(wantDir, "..", "options.json"),
	} {
		if _, err := validateLocalMediaPath(blocked, "", storeDir, true); err == nil {
			t.Fatalf("expected %s to remain blocked", blocked)
		}
	}

	// 3. isAudioCandidate & extractMediaDownloadMeta + buildDownloadableFromMeta
	if !isAudioCandidate(".webm", "audio/webm; codecs=opus", "voice_1.webm") ||
		!isAudioCandidate(".m4a", "audio/mp4", "voice.m4a") ||
		isAudioCandidate(".pdf", "application/pdf", "doc.pdf") {
		t.Fatalf("unexpected isAudioCandidate classification")
	}

	waMsg := &waE2E.Message{
		AudioMessage: &waE2E.AudioMessage{
			URL:           proto.String("https://mmg.whatsapp.net/o1/v/t62.7117-24/abc"),
			DirectPath:    proto.String("/o1/v/t62.7117-24/abc"),
			MediaKey:      []byte{1, 2, 3, 4},
			FileEncSHA256: []byte{5, 6, 7, 8},
			FileSHA256:    []byte{9, 10, 11, 12},
			FileLength:    proto.Uint64(18),
			Mimetype:      proto.String("audio/ogg; codecs=opus"),
			PTT:           proto.Bool(true),
			Seconds:       proto.Uint32(3),
		},
	}
	metaJSON := extractMediaDownloadMeta(waMsg)
	if metaJSON == "" {
		t.Fatalf("expected non-empty media_meta_json")
	}
	dlMsg, metaParsed, err := buildDownloadableFromMeta(metaJSON)
	if err != nil || dlMsg == nil || metaParsed.Kind != "audio" || !metaParsed.PTT {
		t.Fatalf("failed reconstructing AudioMessage: dl=%v meta=%+v err=%v", dlMsg, metaParsed, err)
	}

	// 4. MetaStore UpsertHistoricalMessage + UpdateMessageMediaPath + GET /api/media/{id} Range 206
	ms, err := OpenMetaStore(filepath.Join(storeDir, "bridge_meta.db"))
	if err != nil {
		t.Fatalf("OpenMetaStore failed: %v", err)
	}
	if err := ms.UpsertHistoricalMessage(StoredChatMessage{
		AccountID:     "default",
		MessageID:     "MSG_HIST_AUD_1",
		ChatJID:       "15550199999@s.whatsapp.net",
		MsgType:       "audio",
		Timestamp:     2000,
		HasMedia:      true,
		MediaMimetype: "audio/ogg",
		MediaMetaJSON: metaJSON,
	}); err != nil {
		t.Fatalf("UpsertHistoricalMessage failed: %v", err)
	}
	if err := ms.UpdateMessageMediaPath("default", "MSG_HIST_AUD_1", filepath.ToSlash(voiceFile), "voice.ogg", "audio/ogg"); err != nil {
		t.Fatalf("UpdateMessageMediaPath failed: %v", err)
	}
	gotPath, gotName, gotMime, gotMeta, err := ms.GetMessageMediaFull("default", "MSG_HIST_AUD_1")
	if err != nil || gotPath != filepath.ToSlash(voiceFile) || gotName != "voice.ogg" || gotMime != "audio/ogg" || gotMeta == "" {
		t.Fatalf("unexpected GetMessageMediaFull: path=%q name=%q mime=%q meta=%q err=%v", gotPath, gotName, gotMime, gotMeta, err)
	}

	mgr := NewBridgeManager(cfg, "", true, storeDir, ms)
	defer mgr.Close()
	reqRange := httptest.NewRequest(http.MethodGet, "/api/media/MSG_HIST_AUD_1", nil)
	reqRange.Header.Set("Range", "bytes=0-3")
	wRange := httptest.NewRecorder()
	mgr.buildMux().ServeHTTP(wRange, reqRange)
	if wRange.Code != http.StatusPartialContent || wRange.Body.String() != "OggS" {
		t.Fatalf("expected HTTP 206 Range 'OggS', got %d %q", wRange.Code, wRange.Body.String())
	}

	// 5. pruneExpiredMedia deletes stale files and preserves fresh/protected ones
	staleFile := filepath.Join(wantDir, "stale_voice.ogg")
	_ = os.WriteFile(staleFile, []byte("old"), 0644)
	oldTime := time.Now().Add(-20 * 24 * time.Hour)
	_ = os.Chtimes(staleFile, oldTime, oldTime)
	if removed := pruneExpiredMedia(wantDir, 14); removed != 1 {
		t.Fatalf("expected 1 stale file pruned, got %d", removed)
	}
	if _, err := os.Stat(voiceFile); err != nil {
		t.Fatalf("expected fresh voiceFile preserved, got %v", err)
	}

	// 6. Optional FFmpeg transcoding check (runs if ffmpeg is installed in PATH)
	if _, lookErr := exec.LookPath("ffmpeg"); lookErr == nil {
		// Generate 0.2s silent WAV PCM header+samples in memory
		wav := buildMinimalSilenceWAV(8000, 1600)
		ogg, oerr := transcodeToOggOpus(context.Background(), wav, ".wav")
		if oerr != nil || len(ogg) < 4 || string(ogg[:4]) != "OggS" {
			t.Fatalf("expected valid OggS from transcodeToOggOpus, got len=%d err=%v", len(ogg), oerr)
		}
		mp3, merr := transcodeToMP3(context.Background(), ogg, ".ogg")
		if merr != nil || len(mp3) < 16 {
			t.Fatalf("expected valid MP3 from transcodeToMP3, got len=%d err=%v", len(mp3), merr)
		}
	}
}

func buildMinimalSilenceWAV(sampleRate, numSamples int) []byte {
	dataSize := numSamples * 2
	buf := bytes.NewBuffer(make([]byte, 0, 44+dataSize))
	buf.WriteString("RIFF")
	_ = binary.Write(buf, binary.LittleEndian, uint32(36+dataSize))
	buf.WriteString("WAVEfmt ")
	_ = binary.Write(buf, binary.LittleEndian, uint32(16))
	_ = binary.Write(buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(buf, binary.LittleEndian, uint32(sampleRate))
	_ = binary.Write(buf, binary.LittleEndian, uint32(sampleRate*2))
	_ = binary.Write(buf, binary.LittleEndian, uint16(2))
	_ = binary.Write(buf, binary.LittleEndian, uint16(16))
	buf.WriteString("data")
	_ = binary.Write(buf, binary.LittleEndian, uint32(dataSize))
	buf.Write(make([]byte, dataSize))
	return buf.Bytes()
}

func TestMediaAvailableFlagFavoritesListsAndAvatarEndpoint(t *testing.T) {
	storeDir := t.TempDir()
	ms, err := OpenMetaStore(filepath.Join(storeDir, "bridge_meta.db"))
	if err != nil {
		t.Fatalf("OpenMetaStore failed: %v", err)
	}
	defer ms.Close()

	chatJID := "15550199999@s.whatsapp.net"
	_ = ms.UpsertChatMessage(StoredChatMessage{
		AccountID:     "default",
		MessageID:     "MSG_LEGACY",
		ChatJID:       chatJID,
		MsgType:       "audio",
		Timestamp:     100,
		HasMedia:      true,
		MediaMimetype: "audio/ogg",
	})
	_ = ms.UpsertChatMessage(StoredChatMessage{
		AccountID:     "default",
		MessageID:     "MSG_LAZY",
		ChatJID:       chatJID,
		MsgType:       "image",
		Timestamp:     200,
		HasMedia:      true,
		MediaMimetype: "image/jpeg",
		MediaMetaJSON: `{"kind":"image","direct_path":"/x"}`,
	})
	msgs, err := ms.ListChatMessages("default", chatJID, 10, 0)
	if err != nil || len(msgs) != 2 {
		t.Fatalf("expected 2 messages, got %d err=%v", len(msgs), err)
	}
	if msgs[0].MediaAvailable {
		t.Fatalf("expected legacy uncached message MediaAvailable=false")
	}
	if !msgs[1].MediaAvailable {
		t.Fatalf("expected lazy-downloadable message MediaAvailable=true")
	}

	cfg := defaultConfig()
	mgr := NewBridgeManager(cfg, "", true, storeDir, ms)
	defer mgr.Close()

	// Unnamed UNREAD preset must be marked inactive; unnamed FAVORITES -> "Favoritos"; custom "Trabajo" kept active
	mgr.handleLabelEditEvent(&events.LabelEdit{
		LabelID: "1",
		Action:  &waSyncAction.LabelEditAction{Type: waSyncAction.LabelEditAction_UNREAD.Enum()},
	})
	mgr.handleLabelEditEvent(&events.LabelEdit{
		LabelID: "fav_empty",
		Action:  &waSyncAction.LabelEditAction{Type: waSyncAction.LabelEditAction_FAVORITES.Enum()},
	})
	mgr.handleLabelEditEvent(&events.LabelEdit{
		LabelID: "10",
		Action: &waSyncAction.LabelEditAction{
			Name: proto.String("Trabajo"),
			Type: waSyncAction.LabelEditAction_CUSTOM.Enum(),
		},
	})
	// Raw FavoritesAction sync + LabelReorderingAction
	mgr.handleRawAppStateEvent(nil, &events.AppState{
		SyncActionValue: &waSyncAction.SyncActionValue{
			FavoritesAction: &waSyncAction.FavoritesAction{
				Favorites: []*waSyncAction.FavoritesAction_Favorite{
					{ID: proto.String(chatJID)},
				},
			},
			LabelReorderingAction: &waSyncAction.LabelReorderingAction{
				SortedLabelIDs: []int32{10},
			},
		},
	})

	lists, lerr := ms.ListChatLists("default")
	if lerr != nil {
		t.Fatalf("ListChatLists failed: %v", lerr)
	}
	foundFav := false
	foundWork := false
	for _, l := range lists {
		if l.ListID == "1" {
			t.Fatalf("expected unnamed UNREAD preset excluded from active lists, got %+v", l)
		}
		if l.ListID == "favorites" && l.Name == "Favoritos" && l.Count == 1 {
			foundFav = true
		}
		if l.ListID == "10" && l.Name == "Trabajo" && l.OrderIndex == 0 {
			foundWork = true
		}
	}
	if !foundFav || !foundWork {
		t.Fatalf("expected Favoritos (count=1) and ordered Trabajo list, got %+v", lists)
	}

	// Verify /api/chats/{jid}/avatar 404 -> cached JPEG 200 -> invalidate 404
	mux := mgr.buildMux()
	wMiss := httptest.NewRecorder()
	mux.ServeHTTP(wMiss, httptest.NewRequest(http.MethodGet, "/api/chats/15550199999%40s.whatsapp.net/avatar", nil))
	if wMiss.Code != http.StatusNotFound {
		t.Fatalf("expected 404 when avatar uncached & offline, got %d", wMiss.Code)
	}

	avPath := avatarCacheFilePath(storeDir, chatJID)
	if err := os.MkdirAll(filepath.Dir(avPath), 0755); err != nil {
		t.Fatalf("mkdir avatars: %v", err)
	}
	jpegBytes := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00, 0x01}
	if err := os.WriteFile(avPath, jpegBytes, 0644); err != nil {
		t.Fatalf("write avatar: %v", err)
	}
	wHit := httptest.NewRecorder()
	mux.ServeHTTP(wHit, httptest.NewRequest(http.MethodGet, "/api/chats/15550199999%40s.whatsapp.net/avatar", nil))
	if wHit.Code != http.StatusOK || !strings.HasPrefix(wHit.Header().Get("Content-Type"), "image/jpeg") || !bytes.Equal(wHit.Body.Bytes(), jpegBytes) {
		t.Fatalf("expected 200 JPEG avatar hit, got code=%d ct=%q len=%d", wHit.Code, wHit.Header().Get("Content-Type"), wHit.Body.Len())
	}

	mgr.invalidateAvatarCache(types.JID{User: "15550199999", Server: types.DefaultUserServer}.String())
	wCleared := httptest.NewRecorder()
	mux.ServeHTTP(wCleared, httptest.NewRequest(http.MethodGet, "/api/chats/15550199999%40s.whatsapp.net/avatar", nil))
	if wCleared.Code != http.StatusNotFound {
		t.Fatalf("expected 404 after invalidateAvatarCache, got %d", wCleared.Code)
	}
}

func TestBulkChatActionsEndpoint(t *testing.T) {
	storeDir := t.TempDir()
	ms, err := OpenMetaStore(filepath.Join(storeDir, "bridge_meta.db"))
	if err != nil {
		t.Fatalf("OpenMetaStore failed: %v", err)
	}
	defer ms.Close()

	j1 := "15550191111@s.whatsapp.net"
	j2 := "120363000000000001@g.us"
	_ = ms.UpsertChatMessage(StoredChatMessage{AccountID: "default", MessageID: "B1", ChatJID: j1, Body: "Hi 1", Timestamp: 100})
	_ = ms.UpsertChatMessage(StoredChatMessage{AccountID: "default", MessageID: "B2", ChatJID: j2, Body: "Hi 2", Timestamp: 200, IsGroup: true})

	cfg := defaultConfig()
	mgr := NewBridgeManager(cfg, "", false, storeDir, ms)
	defer mgr.Close()
	mux := mgr.buildMux()

	doBulk := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/chats/bulk", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		return w
	}

	// Invalid action & empty chat_jids -> 400
	if w := doBulk(`{"chat_jids":["15550191111@s.whatsapp.net"],"action":"explode"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid bulk action, got %d", w.Code)
	}
	if w := doBulk(`{"chat_jids":[],"action":"archive"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on empty chat_jids, got %d", w.Code)
	}

	// Archive both
	if w := doBulk(`{"chat_jids":["` + j1 + `","` + j2 + `"],"action":"archive"}`); w.Code != http.StatusOK {
		t.Fatalf("expected 200 on bulk archive, got %d: %s", w.Code, w.Body.String())
	}
	if cnt := ms.CountArchivedChats("default"); cnt != 2 {
		t.Fatalf("expected 2 archived chats, got %d", cnt)
	}

	// Unarchive j1
	if w := doBulk(`{"chat_jids":["` + j1 + `"],"action":"unarchive"}`); w.Code != http.StatusOK {
		t.Fatalf("expected 200 on bulk unarchive, got %d", w.Code)
	}
	if cnt := ms.CountArchivedChats("default"); cnt != 1 {
		t.Fatalf("expected 1 archived chat remaining, got %d", cnt)
	}

	// Mark unread then read
	if w := doBulk(`{"chat_jids":["` + j1 + `"],"action":"mark_unread"}`); w.Code != http.StatusOK {
		t.Fatalf("expected 200 on mark_unread, got %d", w.Code)
	}
	chats1, _ := ms.ListChats("default", 10)
	for _, c := range chats1 {
		if c.ChatJID == j1 && !c.MarkedUnread {
			t.Fatalf("expected MarkedUnread=true on %s", j1)
		}
	}
	if w := doBulk(`{"chat_jids":["` + j1 + `"],"action":"mark_read"}`); w.Code != http.StatusOK {
		t.Fatalf("expected 200 on mark_read, got %d", w.Code)
	}
	chats2, _ := ms.ListChats("default", 10)
	for _, c := range chats2 {
		if c.ChatJID == j1 && (c.MarkedUnread || c.UnreadCount != 0) {
			t.Fatalf("expected read state cleared on %s, got %+v", j1, c)
		}
	}

	// Delete j1 removes chat + messages
	if w := doBulk(`{"chat_jids":["` + j1 + `"],"action":"delete"}`); w.Code != http.StatusOK {
		t.Fatalf("expected 200 on bulk delete, got %d", w.Code)
	}
	msgsAfter, _ := ms.ListChatMessages("default", j1, 10, 0)
	chatsAfter, _ := ms.ListChats("default", 10)
	if len(msgsAfter) != 0 || len(chatsAfter) != 1 || chatsAfter[0].ChatJID != j2 {
		t.Fatalf("expected %s completely deleted, msgs=%d chats=%+v", j1, len(msgsAfter), chatsAfter)
	}
}

func TestListMembersEnsureChatsLIDMergeAndArchivedVisibility(t *testing.T) {
	storeDir := t.TempDir()
	ms, err := OpenMetaStore(filepath.Join(storeDir, "bridge_meta.db"))
	if err != nil {
		t.Fatalf("OpenMetaStore failed: %v", err)
	}

	cfg := defaultConfig()
	mgr := NewBridgeManager(cfg, "", true, storeDir, ms)
	defer mgr.Close()

	// MetaKV round-trip
	if err := ms.SetMetaKV("appstate_list_sync_v:default", "2.6.1"); err != nil {
		t.Fatalf("SetMetaKV failed: %v", err)
	}
	if got := ms.GetMetaKV("appstate_list_sync_v:default"); got != "2.6.1" {
		t.Fatalf("expected MetaKV '2.6.1', got %q", got)
	}

	// Localized system presets (even with non-empty localized names) must stay inactive
	mgr.handleLabelEditEvent(&events.LabelEdit{
		LabelID: "sys_unread",
		Action: &waSyncAction.LabelEditAction{
			Name: proto.String("No leídos"),
			Type: waSyncAction.LabelEditAction_UNREAD.Enum(),
		},
	})
	mgr.handleLabelEditEvent(&events.LabelEdit{
		LabelID: "sys_groups",
		Action: &waSyncAction.LabelEditAction{
			Name: proto.String("Grupos"),
			Type: waSyncAction.LabelEditAction_GROUPS.Enum(),
		},
	})
	mgr.handleLabelEditEvent(&events.LabelEdit{
		LabelID: "20",
		Action: &waSyncAction.LabelEditAction{
			Name: proto.String("Trabajo"),
			Type: waSyncAction.LabelEditAction_CUSTOM.Enum(),
		},
	})

	// Populate 10 list members:
	// 1-3: active chats, 4-7: archived chats, 8-9: zero-history contacts added only via SetChatListMember,
	// 10: added under @lid and reconciled to PN JID via MergeChatJID.
	for i := 1; i <= 3; i++ {
		jid := fmt.Sprintf("155502000%02d@s.whatsapp.net", i)
		_ = ms.UpsertChatMeta(StoredChat{AccountID: "default", ChatJID: jid, Name: fmt.Sprintf("Work Active %d", i), LastTS: int64(1000 + i)})
		_ = ms.SetChatListMember("default", "20", jid, true)
	}
	for i := 4; i <= 7; i++ {
		jid := fmt.Sprintf("155502000%02d@s.whatsapp.net", i)
		_ = ms.UpsertChatMeta(StoredChat{AccountID: "default", ChatJID: jid, Name: fmt.Sprintf("Work Arch %d", i), LastTS: int64(900 + i), Archived: true})
		_ = ms.SetChatListMember("default", "20", jid, true)
	}
	for i := 8; i <= 9; i++ {
		jid := fmt.Sprintf("155502000%02d@s.whatsapp.net", i)
		_ = ms.SetChatListMember("default", "20", jid, true)
	}
	lidJID := "999888777666@lid"
	pnJID := "15550200010@s.whatsapp.net"
	_ = ms.SetChatListMember("default", "20", lidJID, true)
	if err := ms.MergeChatJID("default", lidJID, pnJID); err != nil {
		t.Fatalf("MergeChatJID failed: %v", err)
	}
	_ = ms.UpdateChatName("default", pnJID, "Work Merged LID", false)

	// Extra non-list active chats so limit=5 would truncate list members without preservation
	for i := 1; i <= 6; i++ {
		_ = ms.UpsertChatMeta(StoredChat{
			AccountID: "default",
			ChatJID:   fmt.Sprintf("155503000%02d@s.whatsapp.net", i),
			Name:      fmt.Sprintf("Recent Other %d", i),
			LastTS:    int64(5000 + i),
		})
	}

	mux := mgr.buildMux()
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/chats?limit=5", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 from /api/chats, got %d", w.Code)
	}
	var resp struct {
		OK    bool             `json:"ok"`
		Chats []StoredChat     `json:"chats"`
		Lists []StoredChatList `json:"lists"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if len(resp.Lists) != 1 || resp.Lists[0].ListID != "20" || resp.Lists[0].Name != "Trabajo" || resp.Lists[0].Count != 10 {
		t.Fatalf("expected only Trabajo list with count=10 (system presets hidden), got %+v", resp.Lists)
	}

	workMembers := 0
	foundMerged := false
	for _, c := range resp.Chats {
		for _, lid := range c.ListIDs {
			if lid == "20" {
				workMembers++
				if c.ChatJID == pnJID {
					foundMerged = true
				}
			}
		}
		if c.ChatJID == lidJID {
			t.Fatalf("expected @lid %s to be merged away", lidJID)
		}
	}
	if workMembers != 10 || !foundMerged {
		t.Fatalf("expected all 10 Trabajo members (including merged PN %s) returned, got %d", pnJID, workMembers)
	}
}

func TestBroadcastAndGroupPictureBase64(t *testing.T) {
	storeDir := t.TempDir()
	ms, err := OpenMetaStore(filepath.Join(storeDir, "bridge_meta.db"))
	if err != nil {
		t.Fatalf("OpenMetaStore failed: %v", err)
	}
	defer ms.Close()

	cfg := defaultConfig()
	mgr := NewBridgeManager(cfg, "", false, storeDir, ms)
	defer mgr.Close()
	mux := mgr.buildMux()

	// 1. decodeBase64Media handles data:image/jpeg;base64,...
	rawImg, mimeType, err := decodeBase64Media("data:image/jpeg;base64,/9j/4AAQ", 1024*1024)
	if err != nil || len(rawImg) == 0 || mimeType != "image/jpeg" {
		t.Fatalf("decodeBase64Media jpeg failed: len=%d mime=%s err=%v", len(rawImg), mimeType, err)
	}

	// 2. /api/broadcast accepts media_base64 (sync job completes with disconnected error, not 400 missing media)
	wOK := httptest.NewRecorder()
	bodyOK := `{"targets":["15550199999"],"media_base64":"data:image/jpeg;base64,/9j/4AAQ","filename":"sala.jpg","sync":true}`
	mux.ServeHTTP(wOK, httptest.NewRequest(http.MethodPost, "/api/broadcast", bytes.NewBufferString(bodyOK)))
	if wOK.Code != http.StatusOK {
		t.Fatalf("expected 200 accepting media_base64 on /api/broadcast, got %d: %s", wOK.Code, wOK.Body.String())
	}

	// 3. /api/broadcast rejects invalid media_base64 with HTTP 400
	wBad := httptest.NewRecorder()
	bodyBad := `{"targets":["15550199999"],"media_base64":"!!!not-base64!!!"}`
	mux.ServeHTTP(wBad, httptest.NewRequest(http.MethodPost, "/api/broadcast", bytes.NewBufferString(bodyBad)))
	if wBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid media_base64 broadcast, got %d: %s", wBad.Code, wBad.Body.String())
	}

	// 4. /api/group/picture rejects invalid media_base64 with HTTP 400
	wPicBad := httptest.NewRecorder()
	bodyPicBad := `{"group_id":"120363012345678901@g.us","media_base64":"!!!not-base64!!!"}`
	mux.ServeHTTP(wPicBad, httptest.NewRequest(http.MethodPost, "/api/group/picture", bytes.NewBufferString(bodyPicBad)))
	if wPicBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid media_base64 group picture, got %d: %s", wPicBad.Code, wPicBad.Body.String())
	}

	// 5. /api/group/picture decodes valid media_base64 and reaches WhatsApp connection check (502)
	wPicOK := httptest.NewRecorder()
	bodyPicOK := `{"group_id":"120363012345678901@g.us","media_base64":"data:image/jpeg;base64,/9j/4AAQ"}`
	mux.ServeHTTP(wPicOK, httptest.NewRequest(http.MethodPost, "/api/group/picture", bytes.NewBufferString(bodyPicOK)))
	if wPicOK.Code != http.StatusBadGateway {
		t.Fatalf("expected 502 (disconnected) after valid media_base64 group picture, got %d: %s", wPicOK.Code, wPicOK.Body.String())
	}
}

func TestSendMessageMimeTypeHintCompatibility(t *testing.T) {
	var req sendMessageRequest
	raw := `{"recipient":"15550199999","media_base64":"/9j/4AAQ","mime_type":"image/jpeg"}`
	if err := json.Unmarshal([]byte(raw), &req); err != nil {
		t.Fatalf("failed unmarshaling sendMessageRequest with mime_type: %v", err)
	}
	if req.MimeType != "image/jpeg" {
		t.Fatalf("expected mime_type=image/jpeg, got %q", req.MimeType)
	}

	gotMime, gotName := applyMimeTypeHint("", req.MimeType, "attachment")
	if gotMime != "image/jpeg" || gotName != "attachment.jpg" {
		t.Fatalf("expected (image/jpeg, attachment.jpg), got (%q, %q)", gotMime, gotName)
	}
	gotMime2, gotName2 := applyMimeTypeHint("image/png", "image/jpeg", "custom.png")
	if gotMime2 != "image/png" || gotName2 != "custom.png" {
		t.Fatalf("expected explicit mime/filename preserved, got (%q, %q)", gotMime2, gotName2)
	}
	_, gotPdf := applyMimeTypeHint("", "application/pdf", "")
	if gotPdf != "attachment.pdf" {
		t.Fatalf("expected attachment.pdf, got %q", gotPdf)
	}
}

func TestAIInboxRecentMessagesAndAIExclude(t *testing.T) {
	storeDir := t.TempDir()
	ms, err := OpenMetaStore(filepath.Join(storeDir, "bridge_meta.db"))
	if err != nil {
		t.Fatalf("OpenMetaStore failed: %v", err)
	}
	defer ms.Close()

	now := time.Now().Unix()
	activeJID := "120363010001@g.us"
	archJID := "120363010002@g.us"
	mutedJID := "120363010003@g.us"
	exclJID := "120363010004@g.us"
	lidJID := "777666555444@lid"
	pnJID := "15550195555@s.whatsapp.net"

	_ = ms.UpsertChatMeta(StoredChat{AccountID: "default", ChatJID: activeJID, Name: "Familia", IsGroup: true, LastTS: now, UnreadCount: 2})
	_ = ms.UpsertChatMeta(StoredChat{AccountID: "default", ChatJID: archJID, Name: "Viejo", IsGroup: true, LastTS: now, Archived: true})
	_ = ms.UpsertChatMeta(StoredChat{AccountID: "default", ChatJID: mutedJID, Name: "Ruido", IsGroup: true, LastTS: now, MuteEndTime: -1})
	_ = ms.UpsertChatMeta(StoredChat{AccountID: "default", ChatJID: exclJID, Name: "Privado", IsGroup: true, LastTS: now})
	_ = ms.SetChatAIExcluded("default", exclJID, true)

	_ = ms.UpsertChatList(StoredChatList{AccountID: "default", ListID: "10", Name: "Trabajo", ListType: "CUSTOM", IsActive: true})
	_ = ms.SetChatListMember("default", "10", activeJID, true)

	// MergeChatJID preserves ai_excluded from @lid -> PN
	_ = ms.SetChatAIExcluded("default", lidJID, true)
	if err := ms.MergeChatJID("default", lidJID, pnJID); err != nil {
		t.Fatalf("MergeChatJID failed: %v", err)
	}
	chatsCheck, _ := ms.ListChats("default", 20)
	mergedExcluded := false
	for _, c := range chatsCheck {
		if c.ChatJID == pnJID && c.AIExcluded {
			mergedExcluded = true
		}
	}
	if !mergedExcluded {
		t.Fatalf("expected MergeChatJID to preserve ai_excluded on %s", pnJID)
	}

	// Seed messages
	_ = ms.UpsertChatMessage(StoredChatMessage{AccountID: "default", MessageID: "M_ACT_IN", ChatJID: activeJID, Sender: "15550191111", SenderName: "Ana", Body: "Traer pan", Timestamp: now - 60, FromMe: false})
	_ = ms.UpsertChatMessage(StoredChatMessage{AccountID: "default", MessageID: "M_ACT_OUT", ChatJID: activeJID, Body: "Ok voy", Timestamp: now - 30, FromMe: true})
	_ = ms.UpsertChatMessage(StoredChatMessage{AccountID: "default", MessageID: "M_ACT_OLD", ChatJID: activeJID, Sender: "15550191111", SenderName: "Ana", Body: "Mensaje viejo", Timestamp: now - 48*3600, FromMe: false})
	_ = ms.UpsertChatMessage(StoredChatMessage{AccountID: "default", MessageID: "M_ARCH", ChatJID: archJID, Sender: "15550192222", Body: "Archivado", Timestamp: now - 50, FromMe: false})
	_ = ms.UpsertChatMessage(StoredChatMessage{AccountID: "default", MessageID: "M_MUTE", ChatJID: mutedJID, Sender: "15550193333", Body: "Silenciado", Timestamp: now - 40, FromMe: false})
	_ = ms.UpsertChatMessage(StoredChatMessage{AccountID: "default", MessageID: "M_EXCL", ChatJID: exclJID, Sender: "15550194444", Body: "Secreto", Timestamp: now - 20, FromMe: false})

	cfg := defaultConfig()
	mgr := NewBridgeManager(cfg, "", false, storeDir, ms)
	defer mgr.Close()
	mux := mgr.buildMux()

	fetchRecent := func(qs string) []RecentMessageItem {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/messages/recent"+qs, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("GET /api/messages/recent%s failed %d: %s", qs, w.Code, w.Body.String())
		}
		var resp struct {
			OK       bool                `json:"ok"`
			Messages []RecentMessageItem `json:"messages"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("invalid json: %v", err)
		}
		return resp.Messages
	}

	// Default: excludes own, old (>24h), archived, ai_excluded; includes active + muted
	defMsgs := fetchRecent("?since_hours=24")
	if len(defMsgs) != 2 {
		t.Fatalf("expected 2 messages by default (active + muted), got %d: %+v", len(defMsgs), defMsgs)
	}

	// exclude_muted=true -> only M_ACT_IN
	noMute := fetchRecent("?since_hours=24&exclude_muted=true")
	if len(noMute) != 1 || noMute[0].MessageID != "M_ACT_IN" {
		t.Fatalf("expected only M_ACT_IN with exclude_muted=true, got %+v", noMute)
	}

	// list_name + unread_only + include_own
	listMsgs := fetchRecent("?since_hours=24&list_name=trabajo&unread_only=true&include_own=true")
	if len(listMsgs) != 2 || listMsgs[0].MessageID != "M_ACT_OUT" {
		t.Fatalf("expected 2 Trabajo messages with own included, got %+v", listMsgs)
	}

	// query + exclude_archived=false
	archMsgs := fetchRecent("?since_hours=24&exclude_archived=false&query=archivado")
	if len(archMsgs) != 1 || archMsgs[0].MessageID != "M_ARCH" {
		t.Fatalf("expected M_ARCH when exclude_archived=false, got %+v", archMsgs)
	}

	// excluded_chats CSV filter
	csvExcl := fetchRecent("?since_hours=24&excluded_chats=" + activeJID)
	if len(csvExcl) != 1 || csvExcl[0].MessageID != "M_MUTE" {
		t.Fatalf("expected activeJID excluded via excluded_chats, got %+v", csvExcl)
	}

	// POST /api/chats/{jid}/ai-exclude + bulk ai_include
	wExcl := httptest.NewRecorder()
	mux.ServeHTTP(wExcl, httptest.NewRequest(http.MethodPost, "/api/chats/"+activeJID+"/ai-exclude", bytes.NewBufferString(`{"excluded":true}`)))
	if wExcl.Code != http.StatusOK {
		t.Fatalf("expected 200 on ai-exclude, got %d", wExcl.Code)
	}
	if got := fetchRecent("?since_hours=24&exclude_muted=true"); len(got) != 0 {
		t.Fatalf("expected 0 after excluding activeJID, got %+v", got)
	}
	wBulk := httptest.NewRecorder()
	mux.ServeHTTP(wBulk, httptest.NewRequest(http.MethodPost, "/api/chats/bulk", bytes.NewBufferString(`{"chat_jids":["`+activeJID+`"],"action":"ai_include"}`)))
	if wBulk.Code != http.StatusOK {
		t.Fatalf("expected 200 on bulk ai_include, got %d", wBulk.Code)
	}
	if got := fetchRecent("?since_hours=24&exclude_muted=true"); len(got) != 1 {
		t.Fatalf("expected 1 after bulk ai_include, got %+v", got)
	}
}

func TestMessageTranscriptCacheEndpoint(t *testing.T) {
	dir := t.TempDir()
	meta, err := OpenMetaStore(filepath.Join(dir, "meta.db"))
	if err != nil {
		t.Fatalf("open meta: %v", err)
	}
	defer meta.Close()

	cfg := defaultConfig()
	mgr := NewBridgeManager(cfg, "", false, dir, meta)
	defer mgr.Close()
	mux := mgr.buildMux()

	chatJID := "59899111222@s.whatsapp.net"
	now := time.Now().Unix()
	_ = meta.UpsertChatMeta(StoredChat{
		AccountID: defaultAccountID,
		ChatJID:   chatJID,
		Name:      "Contacto Test",
		LastTS:    now - 60,
	})
	_ = meta.UpsertChatMessage(StoredChatMessage{
		AccountID:     defaultAccountID,
		MessageID:     "AUDIO_TR_1",
		ChatJID:       chatJID,
		ChatName:      "Contacto Test",
		Sender:        "59899111222",
		SenderName:    "Contacto Test",
		MsgType:       "audio",
		Timestamp:     now - 60,
		HasMedia:      true,
		MediaMimetype: "audio/ogg",
	})

	// Initially uncached
	wGet0 := httptest.NewRecorder()
	mux.ServeHTTP(wGet0, httptest.NewRequest(http.MethodGet, "/api/messages/AUDIO_TR_1/transcript", nil))
	if wGet0.Code != http.StatusOK {
		t.Fatalf("expected 200 on initial GET transcript, got %d: %s", wGet0.Code, wGet0.Body.String())
	}
	if strings.Contains(wGet0.Body.String(), `"cached":true`) {
		t.Fatalf("expected cached=false initially, got %s", wGet0.Body.String())
	}

	// Save transcript via POST
	wPost := httptest.NewRecorder()
	mux.ServeHTTP(wPost, httptest.NewRequest(http.MethodPost, "/api/messages/AUDIO_TR_1/transcript", bytes.NewBufferString(`{"transcript":"Hola, llegamos a las ocho"}`)))
	if wPost.Code != http.StatusOK {
		t.Fatalf("expected 200 on POST transcript, got %d: %s", wPost.Code, wPost.Body.String())
	}

	// GET returns cached=true
	wGet1 := httptest.NewRecorder()
	mux.ServeHTTP(wGet1, httptest.NewRequest(http.MethodGet, "/api/messages/AUDIO_TR_1/transcript", nil))
	if wGet1.Code != http.StatusOK || !strings.Contains(wGet1.Body.String(), "Hola, llegamos a las ocho") || !strings.Contains(wGet1.Body.String(), `"cached":true`) {
		t.Fatalf("expected cached transcript, got %d: %s", wGet1.Code, wGet1.Body.String())
	}

	// ListChatMessages & ListRecentMessages both include transcript and match query on transcript
	chatMsgs, err := meta.ListChatMessages(defaultAccountID, chatJID, 10, 0)
	if err != nil || len(chatMsgs) != 1 || chatMsgs[0].Transcript != "Hola, llegamos a las ocho" {
		t.Fatalf("expected transcript in ListChatMessages, got err=%v msgs=%+v", err, chatMsgs)
	}
	recentMsgs, err := meta.ListRecentMessages(defaultAccountID, RecentMessagesFilter{SinceHours: 24, Query: "ocho", Limit: 10})
	if err != nil || len(recentMsgs) != 1 || recentMsgs[0].Transcript != "Hola, llegamos a las ocho" {
		t.Fatalf("expected transcript searchable in ListRecentMessages, got err=%v msgs=%+v", err, recentMsgs)
	}
}

func TestHandleGroupInfoJoinLeaveEvents(t *testing.T) {
	dir := t.TempDir()
	meta, err := OpenMetaStore(filepath.Join(dir, "meta.db"))
	if err != nil {
		t.Fatalf("open meta: %v", err)
	}
	defer meta.Close()

	cfg := defaultConfig()
	mgr := NewBridgeManager(cfg, "", false, dir, meta)
	defer mgr.Close()

	groupJID := types.NewJID("120363012345678999", types.GroupServer)
	mgr.groupsCache = []ChatSummary{{JID: groupJID.String(), Name: "Grupo Demo"}}

	member1 := types.NewJID("59899111222", types.DefaultUserServer)
	member2 := types.NewJID("59899333444", types.DefaultUserServer)
	evt := &events.GroupInfo{
		JID:         groupJID,
		Timestamp:   time.Now(),
		Join:       []types.JID{member1},
		Leave:      []types.JID{member2},
		JoinReason: "invite",
	}
	mgr.handleGroupInfoEvent(nil, evt)

	recent, err := meta.ListRecentEvents(10)
	if err != nil {
		t.Fatalf("list recent events: %v", err)
	}
	foundJoin, foundLeave := false, false
	for _, ev := range recent {
		if ev.EventType == "group_join" && strings.Contains(string(ev.Payload), "59899111222") && strings.Contains(string(ev.Payload), "Grupo Demo") {
			foundJoin = true
		}
		if ev.EventType == "group_leave" && strings.Contains(string(ev.Payload), "59899333444") && strings.Contains(string(ev.Payload), "Grupo Demo") {
			foundLeave = true
		}
	}
	if !foundJoin || !foundLeave {
		t.Fatalf("expected both group_join and group_leave events recorded, foundJoin=%v foundLeave=%v events=%+v", foundJoin, foundLeave, recent)
	}
}

func TestUnreadCountAccuracyReadReceiptsAndReconciliation(t *testing.T) {
	dir := t.TempDir()
	meta, err := OpenMetaStore(filepath.Join(dir, "meta.db"))
	if err != nil {
		t.Fatalf("open meta: %v", err)
	}
	defer meta.Close()

	cfg := defaultConfig()
	mgr := NewBridgeManager(cfg, "", false, dir, meta)
	defer mgr.Close()

	chat1 := "59895181346@s.whatsapp.net"
	chat2 := "59896623576@s.whatsapp.net"

	// 1. Incoming messages increment unread_count, duplicate message_id does NOT double-increment
	_ = meta.UpsertChatMessage(StoredChatMessage{AccountID: defaultAccountID, MessageID: "M1", ChatJID: chat1, Body: "Hola 1", Timestamp: 1000})
	_ = meta.UpsertChatMessage(StoredChatMessage{AccountID: defaultAccountID, MessageID: "M1", ChatJID: chat1, Body: "Hola 1", Timestamp: 1000})
	_ = meta.UpsertChatMessage(StoredChatMessage{AccountID: defaultAccountID, MessageID: "M2", ChatJID: chat1, Body: "Hola 2", Timestamp: 1005})

	getUnread := func(jid string) (int, bool) {
		chats, _ := meta.ListChats(defaultAccountID, 50)
		for _, c := range chats {
			if c.ChatJID == jid {
				return c.UnreadCount, c.MarkedUnread
			}
		}
		return -1, false
	}
	if u, _ := getUnread(chat1); u != 2 {
		t.Fatalf("expected unread=2 after 2 unique incoming msgs (+1 dup), got %d", u)
	}

	// 2. Replying (FromMe: true) resets unread_count and marked_unread to 0
	_ = meta.SetChatReadState(defaultAccountID, chat1, false)
	_ = meta.UpsertChatMessage(StoredChatMessage{AccountID: defaultAccountID, MessageID: "M3", ChatJID: chat1, Body: "Te respondo", FromMe: true, Timestamp: 1010})
	if u, mu := getUnread(chat1); u != 0 || mu {
		t.Fatalf("expected unread=0 & marked_unread=false after FromMe reply, got u=%d mu=%v", u, mu)
	}

	// 3. HistorySync lowers unread_count when last_ts >= chats.last_ts, preserves newer live unreads otherwise
	_ = meta.UpsertChatMessage(StoredChatMessage{AccountID: defaultAccountID, MessageID: "M4", ChatJID: chat1, Body: "Nuevo 1", Timestamp: 1020})
	_ = meta.UpsertChatMessage(StoredChatMessage{AccountID: defaultAccountID, MessageID: "M5", ChatJID: chat1, Body: "Nuevo 2", Timestamp: 1025})
	// Older HistorySync snapshot (ts 1015 < 1025) must NOT wipe newer live unreads
	_ = meta.UpsertChatMeta(StoredChat{AccountID: defaultAccountID, ChatJID: chat1, LastTS: 1015, UnreadCount: 0})
	if u, _ := getUnread(chat1); u != 2 {
		t.Fatalf("expected older HistorySync not to wipe newer live unread=2, got %d", u)
	}
	// Up-to-date HistorySync snapshot (ts 1025 >= 1025) with UnreadCount=0 MUST clear unread
	_ = meta.UpsertChatMeta(StoredChat{AccountID: defaultAccountID, ChatJID: chat1, LastTS: 1025, UnreadCount: 0})
	if u, _ := getUnread(chat1); u != 0 {
		t.Fatalf("expected fresh HistorySync unread=0 to clear unread_count, got %d", u)
	}

	// 4. Receipt events: ReadSelf, PlayedSelf, and Read (IsFromMe=true) clear unread; other-user Read & Delivered do NOT
	_ = meta.UpsertChatMessage(StoredChatMessage{AccountID: defaultAccountID, MessageID: "M6", ChatJID: chat1, Body: "Ping", Timestamp: 1030})
	j1Parsed, _ := types.ParseJID(chat1)
	// Delivered receipt must NOT clear unread
	mgr.handleReceiptEvent(nil, &events.Receipt{
		MessageSource: types.MessageSource{Chat: j1Parsed, Sender: j1Parsed, IsFromMe: false},
		Type:          types.ReceiptTypeDelivered,
	})
	if u, _ := getUnread(chat1); u != 1 {
		t.Fatalf("expected Delivered receipt not to clear unread, got %d", u)
	}
	// Read receipt from OTHER user must NOT clear unread
	mgr.handleReceiptEvent(nil, &events.Receipt{
		MessageSource: types.MessageSource{Chat: j1Parsed, Sender: j1Parsed, IsFromMe: false},
		Type:          types.ReceiptTypeRead,
	})
	if u, _ := getUnread(chat1); u != 1 {
		t.Fatalf("expected other-user Read receipt not to clear unread, got %d", u)
	}
	// ReadSelf clears unread
	mgr.handleReceiptEvent(nil, &events.Receipt{
		MessageSource: types.MessageSource{Chat: j1Parsed, Sender: j1Parsed, IsFromMe: false},
		Type:          types.ReceiptTypeReadSelf,
	})
	if u, _ := getUnread(chat1); u != 0 {
		t.Fatalf("expected ReceiptTypeReadSelf to clear unread, got %d", u)
	}
	// Read with IsFromMe=true clears unread
	_ = meta.UpsertChatMessage(StoredChatMessage{AccountID: defaultAccountID, MessageID: "M7", ChatJID: chat1, Body: "Ping 2", Timestamp: 1040})
	mgr.handleReceiptEvent(nil, &events.Receipt{
		MessageSource: types.MessageSource{Chat: j1Parsed, Sender: j1Parsed, IsFromMe: true},
		Type:          types.ReceiptTypeRead,
	})
	if u, _ := getUnread(chat1); u != 0 {
		t.Fatalf("expected self ReceiptTypeRead (IsFromMe=true) to clear unread, got %d", u)
	}

	// 5. unwrapMessage extracts EphemeralMessage text, while protocol/empty frames are ignored by handleIncomingMessage
	ephem := &waE2E.Message{
		EphemeralMessage: &waE2E.FutureProofMessage{
			Message: &waE2E.Message{Conversation: proto.String("Mensaje temporal real")},
		},
	}
	if got := extractMessageBody(ephem); got != "Mensaje temporal real" {
		t.Fatalf("expected unwrapped ephemeral text, got %q", got)
	}
	j2Parsed, _ := types.ParseJID(chat2)
	mgr.handleIncomingMessage(nil, &events.Message{
		Info: types.MessageInfo{
			MessageSource: types.MessageSource{Chat: j2Parsed, Sender: j2Parsed, IsFromMe: false},
			ID:            "PROTO_1",
			Timestamp:     time.Unix(2000, 0),
		},
		Message: &waE2E.Message{
			ProtocolMessage: &waE2E.ProtocolMessage{},
		},
	})
	if u, _ := getUnread(chat2); u != -1 {
		t.Fatalf("expected protocol frame to be ignored without creating chat/unread, got unread=%d", u)
	}

	// 6. ReconcileUnreadCounts fixes legacy inflated counters
	_ = meta.UpsertChatMessage(StoredChatMessage{AccountID: defaultAccountID, MessageID: "R1", ChatJID: chat2, Body: "Viejo", Timestamp: 2000})
	_ = meta.UpsertChatMessage(StoredChatMessage{AccountID: defaultAccountID, MessageID: "R2", ChatJID: chat2, Body: "Mi respuesta", FromMe: true, Timestamp: 2010})
	_ = meta.UpsertChatMessage(StoredChatMessage{AccountID: defaultAccountID, MessageID: "R3", ChatJID: chat2, Body: "Nuevo A", Timestamp: 2020})
	_ = meta.UpsertChatMessage(StoredChatMessage{AccountID: defaultAccountID, MessageID: "R4", ChatJID: chat2, Body: "Nuevo B", Timestamp: 2030})
	// Simulate legacy inflated DB state: chat2 has 120, chat1 (last_from_me=1) has 18
	_, _ = meta.db.Exec(`UPDATE chats SET unread_count = 120 WHERE chat_jid = ?`, chat2)
	_ = meta.UpsertChatMessage(StoredChatMessage{AccountID: defaultAccountID, MessageID: "M8", ChatJID: chat1, Body: "Ultimo mio", FromMe: true, Timestamp: 2050})
	_, _ = meta.db.Exec(`UPDATE chats SET unread_count = 18 WHERE chat_jid = ?`, chat1)

	meta.ReconcileUnreadCounts()
	if u, _ := getUnread(chat1); u != 0 {
		t.Fatalf("expected last_from_me=1 chat reconciled to 0, got %d", u)
	}
	if u, _ := getUnread(chat2); u != 2 {
		t.Fatalf("expected inflated chat2 (120) reconciled to 2 real incoming msgs after last reply, got %d", u)
	}
}

func TestAuditStatusPrivacyAgainstList(t *testing.T) {
	listMembers := []StatusPrivacyMember{
		{JID: "59899111222@s.whatsapp.net", Phone: "59899111222", Name: "Ana"},
		{JID: "59899333444@s.whatsapp.net", Phone: "59899333444", Name: "Beto"},
		{JID: "120363012345678901@g.us", Name: "Grupo Oficina", IsGroup: true},
	}

	// 1. Blacklist mode: Ana is excluded, Beto can still see status, group is skipped
	blAudit := auditStatusPrivacyAgainstList(
		types.StatusPrivacyTypeBlacklist,
		[]StatusPrivacyMember{{JID: "59899111222@s.whatsapp.net", Phone: "59899111222", Name: "Ana"}},
		"Trabajo",
		"10",
		true,
		listMembers,
	)
	if !blAudit.ListFound || blAudit.TotalContactsInList != 2 || blAudit.SkippedGroups != 1 || blAudit.ExcludedCount != 1 || blAudit.VisibleCount != 1 {
		t.Fatalf("unexpected blacklist audit: %+v", blAudit)
	}
	if blAudit.VisibleContacts[0].Name != "Beto" || blAudit.ExcludedContacts[0].Name != "Ana" {
		t.Fatalf("expected Beto visible and Ana excluded, got %+v", blAudit)
	}

	// 2. Whitelist mode: only Beto is allowed, so Ana is excluded
	wlAudit := auditStatusPrivacyAgainstList(
		types.StatusPrivacyTypeWhitelist,
		[]StatusPrivacyMember{{JID: "59899333444@s.whatsapp.net", Phone: "59899333444", Name: "Beto"}},
		"Trabajo",
		"10",
		true,
		listMembers,
	)
	if wlAudit.ExcludedCount != 1 || wlAudit.ExcludedContacts[0].Name != "Ana" || wlAudit.VisibleCount != 1 || wlAudit.VisibleContacts[0].Name != "Beto" {
		t.Fatalf("unexpected whitelist audit: %+v", wlAudit)
	}

	// 3. Contacts mode: everyone in list can see status
	allAudit := auditStatusPrivacyAgainstList(
		types.StatusPrivacyTypeContacts,
		nil,
		"Trabajo",
		"10",
		true,
		listMembers,
	)
	if allAudit.ExcludedCount != 0 || allAudit.VisibleCount != 2 {
		t.Fatalf("unexpected contacts audit: %+v", allAudit)
	}
}


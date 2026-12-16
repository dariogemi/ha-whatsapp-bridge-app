package main

import (
	"crypto/subtle"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const (
	bridgeVersion          = "2.1.0"
	defaultAccountID       = "default"
	supervisorIngressIP    = "172.30.32.2"
	maxDownloadBytes       = 50 * 1024 * 1024 // 50 MB outbound media_url
	maxGroupPictureBytes   = 10 * 1024 * 1024 // 10 MB group avatar
)

var nonDigitRe = regexp.MustCompile(`[+\s\-().]+`)

type AppConfig struct {
	APIPort              int      `json:"api_port"`
	BindHost             string   `json:"bind_host"`
	StoreDir             string   `json:"store_dir"`
	APIKey               string   `json:"api_key"`
	RequireAPIKey        bool     `json:"require_api_key"`
	AllowCORS            bool     `json:"allow_cors"`
	DefaultCountryCode   string   `json:"default_country_code"`
	LogLevel             string   `json:"log_level"`
	AutoReconnect        bool     `json:"auto_reconnect"`
	WatchdogSec          int      `json:"watchdog_interval_sec,omitempty"`
	IncomingMessagesMode string   `json:"incoming_messages_mode"`
	IncomingLogLevel     string   `json:"incoming_log_level"`
	DetectOwnMessages    bool     `json:"detect_own_messages"`
	AllowedGroups        []string `json:"allowed_groups"`
	AllowedNumbers       []string `json:"allowed_numbers"`
	MediaDownloadPath    string   `json:"media_download_path"`
	MediaMaxMB           int      `json:"media_max_mb"`
	MediaRetentionDays   int      `json:"media_retention_days"`
	WebhookURL           string   `json:"webhook_url"`
	WebhookSecret        string   `json:"webhook_secret"`
	TypingSimulation     bool     `json:"typing_simulation"`
	BroadcastDelayMs     int      `json:"broadcast_delay_ms"`
}

func defaultConfig() AppConfig {
	return AppConfig{
		APIPort:              8765,
		BindHost:             "0.0.0.0",
		StoreDir:             "./store",
		APIKey:               "",
		RequireAPIKey:        false,
		AllowCORS:            true,
		DefaultCountryCode:   "598",
		LogLevel:             "info",
		AutoReconnect:        true,
		WatchdogSec:          15,
		IncomingMessagesMode: "all",
		IncomingLogLevel:     "COMPACT",
		DetectOwnMessages:    false,
		AllowedGroups:        []string{},
		AllowedNumbers:       []string{},
		MediaDownloadPath:    "",
		MediaMaxMB:           25,
		MediaRetentionDays:   14,
		WebhookURL:           "",
		WebhookSecret:        "",
		TypingSimulation:     false,
		BroadcastDelayMs:     1500,
	}
}

func parseEnvBool(raw string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true, true
	case "0", "false", "no", "off":
		return false, true
	default:
		return false, false
	}
}

func parseEnvCSV(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func applyEnvOverrides(cfg *AppConfig) {
	if v := strings.TrimSpace(os.Getenv("WA_API_PORT")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 1024 && n <= 65535 {
			cfg.APIPort = n
		}
	}
	if v := strings.TrimSpace(os.Getenv("WA_BIND_HOST")); v != "" {
		cfg.BindHost = v
	}
	if v := strings.TrimSpace(os.Getenv("WA_STORE_DIR")); v != "" {
		cfg.StoreDir = v
	}
	if v := strings.TrimSpace(os.Getenv("WA_API_KEY")); v != "" {
		cfg.APIKey = v
	}
	if v, ok := parseEnvBool(os.Getenv("WA_REQUIRE_API_KEY")); ok {
		cfg.RequireAPIKey = v
	}
	if v, ok := parseEnvBool(os.Getenv("WA_ALLOW_CORS")); ok {
		cfg.AllowCORS = v
	}
	if v := strings.TrimSpace(os.Getenv("WA_DEFAULT_COUNTRY_CODE")); v != "" {
		cfg.DefaultCountryCode = nonDigitRe.ReplaceAllString(v, "")
	}
	if v := strings.TrimSpace(os.Getenv("WA_LOG_LEVEL")); v != "" {
		cfg.LogLevel = strings.ToLower(v)
	}
	if v, ok := parseEnvBool(os.Getenv("WA_AUTO_RECONNECT")); ok {
		cfg.AutoReconnect = v
	}
	if v := strings.TrimSpace(os.Getenv("WA_INCOMING_MESSAGES_MODE")); v != "" {
		cfg.IncomingMessagesMode = v
	}
	if v := strings.TrimSpace(os.Getenv("WA_INCOMING_LOG_LEVEL")); v != "" {
		cfg.IncomingLogLevel = v
	}
	if v, ok := parseEnvBool(os.Getenv("WA_DETECT_OWN_MESSAGES")); ok {
		cfg.DetectOwnMessages = v
	}
	if raw := strings.TrimSpace(os.Getenv("WA_ALLOWED_GROUPS")); raw != "" {
		cfg.AllowedGroups = parseEnvCSV(raw)
	}
	if raw := strings.TrimSpace(os.Getenv("WA_ALLOWED_NUMBERS")); raw != "" {
		cfg.AllowedNumbers = parseEnvCSV(raw)
	}
	if v := strings.TrimSpace(os.Getenv("WA_MEDIA_DOWNLOAD_PATH")); v != "" {
		cfg.MediaDownloadPath = v
	}
	if v := strings.TrimSpace(os.Getenv("WA_MEDIA_MAX_MB")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.MediaMaxMB = n
		}
	}
	if v := strings.TrimSpace(os.Getenv("WA_MEDIA_RETENTION_DAYS")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.MediaRetentionDays = n
		}
	}
	if v := strings.TrimSpace(os.Getenv("WA_WEBHOOK_URL")); v != "" {
		cfg.WebhookURL = v
	}
	if v := strings.TrimSpace(os.Getenv("WA_WEBHOOK_SECRET")); v != "" {
		cfg.WebhookSecret = v
	}
	if v, ok := parseEnvBool(os.Getenv("WA_TYPING_SIMULATION")); ok {
		cfg.TypingSimulation = v
	}
	if v := strings.TrimSpace(os.Getenv("WA_BROADCAST_DELAY_MS")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.BroadcastDelayMs = n
		}
	}
}

func normalizeIncomingMode(mode string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", "all":
		return "all", true
	case "disabled":
		return "disabled", true
	case "groups_only":
		return "groups_only", true
	case "numbers_only":
		return "numbers_only", true
	default:
		return "", false
	}
}

func normalizeIncomingLogLevel(lvl string) (string, bool) {
	switch strings.ToUpper(strings.TrimSpace(lvl)) {
	case "", "COMPACT":
		return "COMPACT", true
	case "FULL":
		return "FULL", true
	case "NONE":
		return "NONE", true
	default:
		return "", false
	}
}

func cleanSlashPath(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	slashed := strings.ReplaceAll(trimmed, "\\", "/")
	cleaned := filepath.ToSlash(filepath.Clean(slashed))
	return cleaned
}

func hasPathPrefix(target, prefix string) bool {
	t := strings.TrimRight(strings.ToLower(cleanSlashPath(target)), "/")
	p := strings.TrimRight(strings.ToLower(cleanSlashPath(prefix)), "/")
	if p == "" || t == "" {
		return false
	}
	return t == p || strings.HasPrefix(t, p+"/")
}

func validateConfig(cfg *AppConfig) error {
	cfg.APIKey = strings.TrimSpace(cfg.APIKey)
	if cfg.RequireAPIKey && len(cfg.APIKey) < 16 {
		return fmt.Errorf("require_api_key is true but api_key is missing or shorter than 16 characters")
	}

	mode, ok := normalizeIncomingMode(cfg.IncomingMessagesMode)
	if !ok {
		return fmt.Errorf("invalid incoming_messages_mode: %q (expected all, disabled, groups_only, numbers_only)", cfg.IncomingMessagesMode)
	}
	cfg.IncomingMessagesMode = mode

	inLvl, ok := normalizeIncomingLogLevel(cfg.IncomingLogLevel)
	if !ok {
		return fmt.Errorf("invalid incoming_log_level: %q (expected FULL, COMPACT, NONE)", cfg.IncomingLogLevel)
	}
	cfg.IncomingLogLevel = inLvl

	if cfg.APIPort < 1024 || cfg.APIPort > 65535 {
		cfg.APIPort = 8765
	}
	if strings.TrimSpace(cfg.BindHost) == "" {
		cfg.BindHost = "0.0.0.0"
	}
	if cfg.MediaMaxMB <= 0 {
		cfg.MediaMaxMB = 25
	}
	if cfg.MediaMaxMB > 100 {
		cfg.MediaMaxMB = 100
	}
	if cfg.MediaRetentionDays < 0 {
		cfg.MediaRetentionDays = 0
	}
	if cfg.BroadcastDelayMs < 250 {
		cfg.BroadcastDelayMs = 250
	}
	if cfg.BroadcastDelayMs > 15000 {
		cfg.BroadcastDelayMs = 15000
	}

	cfg.MediaDownloadPath = strings.TrimSpace(cfg.MediaDownloadPath)
	if cfg.MediaDownloadPath != "" {
		norm := cleanSlashPath(cfg.MediaDownloadPath)
		if hasPathPrefix(norm, "/config/www") {
			return fmt.Errorf("media_download_path must not be inside /config/www (public /local/ exposure)")
		}
		if resolved, err := filepath.EvalSymlinks(cfg.MediaDownloadPath); err == nil {
			if hasPathPrefix(filepath.ToSlash(resolved), "/config/www") {
				return fmt.Errorf("media_download_path symlink resolves inside /config/www")
			}
		}
	}

	cfg.WebhookURL = strings.TrimSpace(cfg.WebhookURL)
	if cfg.WebhookURL != "" {
		u, err := url.Parse(cfg.WebhookURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("invalid webhook_url: must be http or https with host")
		}
	}

	return nil
}

func isTrustedIngressRequest(r *http.Request) bool {
	host := strings.TrimSpace(r.RemoteAddr)
	if host == "" {
		return false
	}
	if parsedHost, _, err := net.SplitHostPort(host); err == nil {
		host = parsedHost
	}
	return host == supervisorIngressIP
}

func constantTimeEquals(a, b string) bool {
	if len(a) == 0 || len(b) == 0 {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func extractRequestToken(r *http.Request, allowQuery bool) string {
	if k := strings.TrimSpace(r.Header.Get("X-API-Key")); k != "" {
		return k
	}
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(auth) > 7 && strings.EqualFold(auth[:7], "bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	if allowQuery {
		if q := strings.TrimSpace(r.URL.Query().Get("token")); q != "" {
			return q
		}
	}
	return ""
}

func (m *BridgeManager) checkAPIKey(r *http.Request, allowQuery bool) bool {
	m.mu.RLock()
	key := strings.TrimSpace(m.cfg.APIKey)
	reqKey := m.cfg.RequireAPIKey
	ha := m.haManaged
	m.mu.RUnlock()

	if ha && isTrustedIngressRequest(r) {
		return true
	}
	if key == "" && !reqKey {
		return true
	}
	if key == "" && reqKey {
		return false
	}
	provided := extractRequestToken(r, allowQuery)
	return constantTimeEquals(provided, key)
}

func validateLocalMediaPath(rawPath, mediaDownloadPath, storeDir string, haManaged bool) (string, error) {
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" {
		return "", fmt.Errorf("empty media_path")
	}
	slashed := strings.ReplaceAll(trimmed, "\\", "/")
	for _, seg := range strings.Split(slashed, "/") {
		if seg == ".." {
			return "", fmt.Errorf("media_path must not contain parent traversal")
		}
	}

	cleaned := filepath.Clean(trimmed)
	slashClean := filepath.ToSlash(cleaned)
	lowerBase := strings.ToLower(filepath.Base(slashClean))
	lowerExt := strings.ToLower(filepath.Ext(slashClean))
	if lowerExt == ".db" || lowerBase == "options.json" || lowerBase == "config.json" || strings.Contains(lowerBase, "whatsapp.db") || strings.Contains(lowerBase, "bridge_meta.db") {
		return "", fmt.Errorf("access to protected database or config file denied")
	}

	// Resolve symlinks on existing file or parent dir when possible.
	candidate := cleaned
	if resolved, err := filepath.EvalSymlinks(cleaned); err == nil {
		candidate = resolved
	} else if resolvedDir, errDir := filepath.EvalSymlinks(filepath.Dir(cleaned)); errDir == nil {
		candidate = filepath.Join(resolvedDir, filepath.Base(cleaned))
	}

	// Build allowlist of roots.
	allowedRoots := []string{"/media", "/share", "/config/www"}
	if strings.TrimSpace(mediaDownloadPath) != "" {
		allowedRoots = append(allowedRoots, mediaDownloadPath)
	}
	if !haManaged && strings.TrimSpace(storeDir) != "" {
		allowedRoots = append(allowedRoots, filepath.Join(storeDir, "media"))
	}

	// Check both the literal clean path (handles virtual HA roots like /media on Windows tests)
	// and the EvalSymlinks-resolved path (blocks symlink escapes on Linux/Windows).
	allowLiteral := false
	allowResolved := false
	resolvedSlash := filepath.ToSlash(candidate)

	for _, root := range allowedRoots {
		if hasPathPrefix(slashClean, root) {
			allowLiteral = true
		}
		resRoot := root
		if rRoot, err := filepath.EvalSymlinks(root); err == nil {
			resRoot = rRoot
		}
		if hasPathPrefix(resolvedSlash, filepath.ToSlash(resRoot)) || hasPathPrefix(resolvedSlash, root) {
			allowResolved = true
		}
	}

	// If file exists on disk, require resolved path to match allowlist too (prevents symlink escape).
	if _, err := os.Lstat(cleaned); err == nil {
		if !allowResolved {
			return "", fmt.Errorf("media_path %q resolves outside allowed directories", rawPath)
		}
		return candidate, nil
	}
	if !allowLiteral && !allowResolved {
		return "", fmt.Errorf("media_path %q is outside allowed directories (/media, /share, /config/www)", rawPath)
	}
	return candidate, nil
}

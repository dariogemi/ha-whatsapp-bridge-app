package main

import (
	"database/sql"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func (m *BridgeManager) handleChats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !m.checkAPIKey(r, false) {
		writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"ok": false, "details": "Invalid or missing API Key"})
		return
	}

	limit := 100
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 500 {
			limit = n
		}
	}

	chats, err := m.meta.ListChats(m.AccountID(), limit)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]interface{}{"ok": false, "details": err.Error()})
		return
	}

	// Merge cached groups/channels that have no stored messages yet so users can initiate chats right away
	seen := make(map[string]bool, len(chats))
	for _, c := range chats {
		seen[c.ChatJID] = true
	}

	m.mu.RLock()
	cachedGroups := append([]ChatSummary(nil), m.groupsCache...)
	m.mu.RUnlock()

	for _, g := range cachedGroups {
		if seen[g.JID] || len(chats) >= limit {
			continue
		}
		chats = append(chats, StoredChat{
			AccountID:   m.AccountID(),
			ChatJID:     g.JID,
			Name:        g.Name,
			IsGroup:     g.Type == "group",
			IsChannel:   g.Type == "channel",
			LastMessage: g.Topic,
		})
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":         true,
		"account_id": m.AccountID(),
		"chats":      chats,
	})
}

func (m *BridgeManager) handleChatByJID(w http.ResponseWriter, r *http.Request) {
	if !m.checkAPIKey(r, false) {
		writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"ok": false, "details": "Invalid or missing API Key"})
		return
	}

	trimmed := strings.TrimPrefix(r.URL.Path, "/api/chats/")
	parts := strings.SplitN(trimmed, "/", 2)
	if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "expected /api/chats/{jid}/messages or /api/chats/{jid}/read"})
		return
	}

	chatJID, err := url.PathUnescape(parts[0])
	if err != nil || strings.TrimSpace(chatJID) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "invalid chat jid"})
		return
	}
	action := strings.TrimSuffix(parts[1], "/")

	switch action {
	case "messages":
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		limit := 50
		if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
			if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 200 {
				limit = n
			}
		}
		var beforeTS int64
		if raw := strings.TrimSpace(r.URL.Query().Get("before")); raw != "" {
			if n, err := strconv.ParseInt(raw, 10, 64); err == nil && n > 0 {
				beforeTS = n
			}
		}
		msgs, err := m.meta.ListChatMessages(m.AccountID(), chatJID, limit, beforeTS)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]interface{}{"ok": false, "details": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ok":         true,
			"account_id": m.AccountID(),
			"chat_jid":   chatJID,
			"messages":   msgs,
		})
	case "read":
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if err := m.meta.MarkChatRead(m.AccountID(), chatJID); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]interface{}{"ok": false, "details": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ok":         true,
			"account_id": m.AccountID(),
			"chat_jid":   chatJID,
		})
	default:
		writeJSON(w, http.StatusNotFound, map[string]interface{}{"ok": false, "details": "unknown chat endpoint"})
	}
}

func (m *BridgeManager) handleMediaByID(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !m.checkAPIKey(r, true) {
		writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"ok": false, "details": "Invalid or missing API Key"})
		return
	}

	rawID := strings.TrimPrefix(r.URL.Path, "/api/media/")
	msgID, err := url.PathUnescape(strings.TrimSuffix(rawID, "/"))
	if err != nil || strings.TrimSpace(msgID) == "" || strings.Contains(msgID, "/") {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "invalid message_id"})
		return
	}

	mediaPath, fname, mimeType, err := m.meta.GetMessageMedia(m.AccountID(), msgID)
	if err == sql.ErrNoRows || strings.TrimSpace(mediaPath) == "" {
		writeJSON(w, http.StatusNotFound, map[string]interface{}{"ok": false, "details": "media not found or media_download_path is not configured"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]interface{}{"ok": false, "details": err.Error()})
		return
	}

	m.mu.RLock()
	dlPath := m.cfg.MediaDownloadPath
	stDir := m.storeDir
	ha := m.haManaged
	m.mu.RUnlock()

	safePath, err := validateLocalMediaPath(mediaPath, dlPath, stDir, ha)
	if err != nil {
		writeJSON(w, http.StatusForbidden, map[string]interface{}{"ok": false, "details": err.Error()})
		return
	}

	data, err := os.ReadFile(safePath)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]interface{}{"ok": false, "details": "media file missing on disk"})
		return
	}

	if strings.TrimSpace(mimeType) == "" {
		mimeType = mime.TypeByExtension(filepath.Ext(safePath))
	}
	if strings.TrimSpace(mimeType) == "" {
		mimeType = http.DetectContentType(data)
	}
	if strings.TrimSpace(fname) == "" {
		fname = filepath.Base(safePath)
	}
	fname = strings.ReplaceAll(fname, `"`, "")

	w.Header().Set("Content-Type", mimeType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s"`, fname))
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

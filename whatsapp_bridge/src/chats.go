package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"go.mau.fi/whatsmeow/appstate"
	"go.mau.fi/whatsmeow/types"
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

	limit := 250
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 1000 {
			limit = n
		}
	}

	chats, err := m.meta.ListChats(m.AccountID(), limit)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]interface{}{"ok": false, "details": err.Error()})
		return
	}

	lists, err := m.meta.ListChatLists(m.AccountID())
	if err != nil {
		lists = []StoredChatList{}
	}

	m.mu.RLock()
	cli := m.client
	cachedGroups := append([]ChatSummary(nil), m.groupsCache...)
	m.mu.RUnlock()

	if len(cachedGroups) == 0 && m.IsConnected() {
		gctx, gcancel := context.WithTimeout(r.Context(), 5*time.Second)
		if fetched, gerr := m.ListGroups(gctx, false); gerr == nil {
			cachedGroups = fetched
		}
		gcancel()
	}

	groupNames := make(map[string]ChatSummary, len(cachedGroups))
	for _, g := range cachedGroups {
		groupNames[g.JID] = g
	}

	contactNames := make(map[string]string)
	ownUser := ""
	if cli != nil && cli.Store != nil {
		if cli.Store.ID != nil {
			ownUser = cli.Store.ID.User
		}
		if cli.Store.Contacts != nil {
			if allContacts, cerr := cli.Store.Contacts.GetAllContacts(r.Context()); cerr == nil {
				for rawJID, info := range allContacts {
					norm := normalizeChatJID(r.Context(), cli, rawJID.String(), "")
					if norm.IsEmpty() || norm.Server != types.DefaultUserServer || (ownUser != "" && norm.User == ownUser) {
						continue
					}
					if disp := firstNonEmpty(info.FullName, info.FirstName, info.BusinessName, info.PushName); disp != "" {
						if _, exists := contactNames[norm.String()]; !exists {
							contactNames[norm.String()] = disp
						}
					}
				}
			}
		}
	}

	seen := make(map[string]bool, len(chats))
	archivedCount := 0
	for i := range chats {
		seen[chats[i].ChatJID] = true
		if chats[i].Archived {
			archivedCount++
		}
		if strings.TrimSpace(chats[i].Name) == "" {
			if g, ok := groupNames[chats[i].ChatJID]; ok && strings.TrimSpace(g.Name) != "" {
				chats[i].Name = g.Name
			} else if cname, ok := contactNames[chats[i].ChatJID]; ok {
				chats[i].Name = cname
			}
		}
	}

	// Build separate contacts & groups directory for search without cluttering main chats timeline
	contacts := make([]StoredChat, 0)
	for jidStr, cname := range contactNames {
		if seen[jidStr] {
			continue
		}
		seen[jidStr] = true
		contacts = append(contacts, StoredChat{
			AccountID: m.AccountID(),
			ChatJID:   jidStr,
			Name:      cname,
		})
	}
	for _, g := range cachedGroups {
		if seen[g.JID] {
			continue
		}
		seen[g.JID] = true
		contacts = append(contacts, StoredChat{
			AccountID:   m.AccountID(),
			ChatJID:     g.JID,
			Name:        g.Name,
			IsGroup:     g.Type == "group",
			IsChannel:   g.Type == "channel",
			LastMessage: g.Topic,
		})
	}
	sort.SliceStable(contacts, func(i, j int) bool {
		ni := strings.ToLower(strings.TrimSpace(contacts[i].Name))
		nj := strings.ToLower(strings.TrimSpace(contacts[j].Name))
		if ni != nj {
			return ni < nj
		}
		return contacts[i].ChatJID < contacts[j].ChatJID
	})
	if len(contacts) > 500 {
		contacts = contacts[:500]
	}

	sort.SliceStable(chats, func(i, j int) bool {
		if chats[i].Pinned != chats[j].Pinned {
			return chats[i].Pinned
		}
		if chats[i].LastTS != chats[j].LastTS {
			return chats[i].LastTS > chats[j].LastTS
		}
		if chats[i].PinnedAt != chats[j].PinnedAt {
			return chats[i].PinnedAt > chats[j].PinnedAt
		}
		ni := strings.ToLower(strings.TrimSpace(chats[i].Name))
		nj := strings.ToLower(strings.TrimSpace(chats[j].Name))
		if ni != nj {
			return ni < nj
		}
		return chats[i].ChatJID < chats[j].ChatJID
	})
	if len(chats) > limit {
		chats = chats[:limit]
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":             true,
		"account_id":     m.AccountID(),
		"chats":          chats,
		"contacts":       contacts,
		"lists":          lists,
		"archived_count": archivedCount,
	})
}

func (m *BridgeManager) handleChatsSync(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !m.checkAPIKey(r, false) {
		writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"ok": false, "details": "Invalid or missing API Key"})
		return
	}

	var req struct {
		FullSync bool `json:"full_sync"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	chatsCnt, listsCnt, err := m.SyncAppStateAndContacts(ctx, req.FullSync)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]interface{}{"ok": false, "details": err.Error()})
		return
	}
	archivedCnt := 0
	if m.meta != nil {
		archivedCnt = m.meta.CountArchivedChats(m.AccountID())
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":             true,
		"account_id":     m.AccountID(),
		"chats_count":    chatsCnt,
		"lists_count":    listsCnt,
		"archived_count": archivedCnt,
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
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "expected /api/chats/{jid}/{messages|read|archive|pin}"})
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
		m.mu.RLock()
		cli := m.client
		m.mu.RUnlock()
		if cli != nil && cli.IsConnected() && cli.IsLoggedIn() {
			if parsed, perr := types.ParseJID(chatJID); perr == nil {
				go func(j types.JID) {
					ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
					defer cancel()
					_ = cli.SendAppState(ctx, appstate.BuildMarkChatAsRead(j, true, time.Time{}, nil))
				}(parsed)
			}
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ok":         true,
			"account_id": m.AccountID(),
			"chat_jid":   chatJID,
		})
	case "archive":
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			Archived bool `json:"archived"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "Invalid JSON body"})
			return
		}
		if err := m.meta.SetChatArchived(m.AccountID(), chatJID, req.Archived); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]interface{}{"ok": false, "details": err.Error()})
			return
		}
		m.mu.RLock()
		cli := m.client
		m.mu.RUnlock()
		if cli != nil && cli.IsConnected() && cli.IsLoggedIn() {
			if parsed, perr := types.ParseJID(chatJID); perr == nil {
				go func(j types.JID, arch bool) {
					ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
					defer cancel()
					_ = cli.SendAppState(ctx, appstate.BuildArchive(j, arch, time.Time{}, nil))
				}(parsed, req.Archived)
			}
		}
		m.broadcastChatsSynced("archive_api")
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ok":         true,
			"account_id": m.AccountID(),
			"chat_jid":   chatJID,
			"archived":   req.Archived,
		})
	case "pin":
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			Pinned bool `json:"pinned"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "Invalid JSON body"})
			return
		}
		if err := m.meta.SetChatPinned(m.AccountID(), chatJID, req.Pinned, 0); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]interface{}{"ok": false, "details": err.Error()})
			return
		}
		m.mu.RLock()
		cli := m.client
		m.mu.RUnlock()
		if cli != nil && cli.IsConnected() && cli.IsLoggedIn() {
			if parsed, perr := types.ParseJID(chatJID); perr == nil {
				go func(j types.JID, pin bool) {
					ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
					defer cancel()
					_ = cli.SendAppState(ctx, appstate.BuildPin(j, pin))
				}(parsed, req.Pinned)
			}
		}
		m.broadcastChatsSynced("pin_api")
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ok":         true,
			"account_id": m.AccountID(),
			"chat_jid":   chatJID,
			"pinned":     req.Pinned,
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

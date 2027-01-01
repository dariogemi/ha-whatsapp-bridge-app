package main

import (
	"bytes"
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

	limit := 500
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 2000 {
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
					if norm.IsEmpty() || (ownUser != "" && norm.User == ownUser) {
						continue
					}
					disp := firstNonEmpty(info.FullName, info.FirstName, info.BusinessName, info.PushName)
					if disp == "" {
						continue
					}
					if norm.Server == types.DefaultUserServer {
						if _, exists := contactNames[norm.String()]; !exists {
							contactNames[norm.String()] = disp
						}
					}
					if rawJID.Server == types.HiddenUserServer || rawJID.Server == types.HostedLIDServer {
						rawStr := rawJID.ToNonAD().String()
						if _, exists := contactNames[rawStr]; !exists {
							contactNames[rawStr] = disp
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
		if !strings.HasSuffix(jidStr, "@"+types.DefaultUserServer) || seen[jidStr] {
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
		listCount := 0
		for _, c := range chats {
			if len(c.ListIDs) > 0 {
				listCount++
			}
		}
		otherQuota := limit - listCount
		if otherQuota < 0 {
			otherQuota = 0
		}
		trimmed := make([]StoredChat, 0, limit)
		for _, c := range chats {
			if len(c.ListIDs) > 0 {
				trimmed = append(trimmed, c)
			} else if otherQuota > 0 {
				trimmed = append(trimmed, c)
				otherQuota--
			}
		}
		chats = trimmed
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

func (m *BridgeManager) handleChatsBulk(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !m.checkAPIKey(r, false) {
		writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"ok": false, "details": "Invalid or missing API Key"})
		return
	}

	var req struct {
		ChatJIDs []string `json:"chat_jids"`
		Action   string   `json:"action"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "Invalid JSON body"})
		return
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	switch action {
	case "archive", "unarchive", "mark_read", "mark_unread", "delete", "ai_exclude", "ai_include":
	default:
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "invalid action (expected archive, unarchive, mark_read, mark_unread, delete, ai_exclude, ai_include)"})
		return
	}
	if len(req.ChatJIDs) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "chat_jids is required"})
		return
	}

	accID := m.AccountID()
	seen := make(map[string]bool, len(req.ChatJIDs))
	validJIDs := make([]string, 0, len(req.ChatJIDs))
	updated := 0
	failed := 0

	for _, raw := range req.ChatJIDs {
		jidStr := strings.TrimSpace(raw)
		if jidStr == "" || seen[jidStr] {
			continue
		}
		seen[jidStr] = true

		var err error
		switch action {
		case "archive":
			err = m.meta.SetChatArchived(accID, jidStr, true)
		case "unarchive":
			err = m.meta.SetChatArchived(accID, jidStr, false)
		case "mark_read":
			err = m.meta.MarkChatRead(accID, jidStr)
		case "mark_unread":
			err = m.meta.SetChatReadState(accID, jidStr, false)
		case "delete":
			err = m.meta.DeleteChat(accID, jidStr)
		case "ai_exclude":
			err = m.meta.SetChatAIExcluded(accID, jidStr, true)
		case "ai_include":
			err = m.meta.SetChatAIExcluded(accID, jidStr, false)
		}
		if err != nil {
			failed++
			continue
		}
		updated++
		if action != "ai_exclude" && action != "ai_include" {
			validJIDs = append(validJIDs, jidStr)
		}
	}

	m.mu.RLock()
	cli := m.client
	m.mu.RUnlock()
	if cli != nil && cli.IsConnected() && cli.IsLoggedIn() && len(validJIDs) > 0 {
		go func(jids []string, act string) {
			for idx, js := range jids {
				parsed, perr := types.ParseJID(js)
				if perr != nil {
					continue
				}
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				switch act {
				case "archive":
					_ = cli.SendAppState(ctx, appstate.BuildArchive(parsed, true, time.Time{}, nil))
				case "unarchive":
					_ = cli.SendAppState(ctx, appstate.BuildArchive(parsed, false, time.Time{}, nil))
				case "mark_read":
					_ = cli.SendAppState(ctx, appstate.BuildMarkChatAsRead(parsed, true, time.Time{}, nil))
				case "mark_unread":
					_ = cli.SendAppState(ctx, appstate.BuildMarkChatAsRead(parsed, false, time.Time{}, nil))
				case "delete":
					_ = cli.SendAppState(ctx, appstate.BuildDeleteChat(parsed, time.Time{}, nil, false))
				}
				cancel()
				if idx+1 < len(jids) {
					time.Sleep(150 * time.Millisecond)
				}
			}
		}(validJIDs, action)
	}

	m.broadcastChatsSynced("bulk_" + action)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":         true,
		"account_id": accID,
		"action":     action,
		"updated":    updated,
		"failed":     failed,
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
	case "avatar":
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		data, contentType, aerr := m.GetChatAvatar(r.Context(), chatJID)
		if aerr != nil || len(data) == 0 {
			writeJSON(w, http.StatusNotFound, map[string]interface{}{"ok": false, "details": "avatar not available"})
			return
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "private, max-age=3600")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
	case "unread":
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if err := m.meta.SetChatReadState(m.AccountID(), chatJID, false); err != nil {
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
					_ = cli.SendAppState(ctx, appstate.BuildMarkChatAsRead(j, false, time.Time{}, nil))
				}(parsed)
			}
		}
		m.broadcastChatsSynced("unread_api")
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ok":         true,
			"account_id": m.AccountID(),
			"chat_jid":   chatJID,
			"unread":     true,
		})
	case "delete":
		if r.Method != http.MethodPost && r.Method != http.MethodDelete {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if err := m.meta.DeleteChat(m.AccountID(), chatJID); err != nil {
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
					_ = cli.SendAppState(ctx, appstate.BuildDeleteChat(j, time.Time{}, nil, false))
				}(parsed)
			}
		}
		m.broadcastChatsSynced("delete_api")
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ok":         true,
			"account_id": m.AccountID(),
			"chat_jid":   chatJID,
			"deleted":    true,
		})
	case "ai-exclude":
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			Excluded bool `json:"excluded"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "Invalid JSON body"})
			return
		}
		if err := m.meta.SetChatAIExcluded(m.AccountID(), chatJID, req.Excluded); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]interface{}{"ok": false, "details": err.Error()})
			return
		}
		m.broadcastChatsSynced("ai_exclude_api")
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ok":          true,
			"account_id":  m.AccountID(),
			"chat_jid":    chatJID,
			"ai_excluded": req.Excluded,
		})
	default:
		writeJSON(w, http.StatusNotFound, map[string]interface{}{"ok": false, "details": "unknown chat endpoint"})
	}
}

func parseQueryBool(raw string, def bool) bool {
	v := strings.ToLower(strings.TrimSpace(raw))
	switch v {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return def
	}
}

func (m *BridgeManager) handleRecentMessages(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !m.checkAPIKey(r, false) {
		writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"ok": false, "details": "Invalid or missing API Key"})
		return
	}

	q := r.URL.Query()
	sinceHours := 24.0
	if raw := strings.TrimSpace(q.Get("since_hours")); raw != "" {
		if f, err := strconv.ParseFloat(raw, 64); err == nil && f >= 0 {
			if f > 720 {
				f = 720
			}
			sinceHours = f
		}
	}
	limit := 50
	if raw := strings.TrimSpace(q.Get("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}
	var excludedChats []string
	if raw := strings.TrimSpace(q.Get("excluded_chats")); raw != "" {
		for _, part := range strings.Split(raw, ",") {
			if clean := strings.TrimSpace(part); clean != "" {
				excludedChats = append(excludedChats, clean)
			}
		}
	}

	filter := RecentMessagesFilter{
		SinceHours:        sinceHours,
		UnreadOnly:        parseQueryBool(q.Get("unread_only"), false),
		ListName:          strings.TrimSpace(q.Get("list_name")),
		ExcludeArchived:   parseQueryBool(q.Get("exclude_archived"), true),
		ExcludeMuted:      parseQueryBool(q.Get("exclude_muted"), false),
		ExcludeAIExcluded: parseQueryBool(q.Get("exclude_ai_excluded"), true),
		ExcludedChatJIDs:  excludedChats,
		Query:             strings.TrimSpace(q.Get("query")),
		Limit:             limit,
		IncludeOwn:        parseQueryBool(q.Get("include_own"), false),
	}

	items, err := m.meta.ListRecentMessages(m.AccountID(), filter)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]interface{}{"ok": false, "details": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":          true,
		"account_id":  m.AccountID(),
		"count":       len(items),
		"since_hours": sinceHours,
		"messages":    items,
	})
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

	mediaPath, fname, mimeType, mediaMetaJSON, err := m.meta.GetMessageMediaFull(m.AccountID(), msgID)
	if err == sql.ErrNoRows {
		writeJSON(w, http.StatusNotFound, map[string]interface{}{"ok": false, "details": "media not found"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]interface{}{"ok": false, "details": err.Error()})
		return
	}

	m.mu.RLock()
	cfgCopy := m.cfg
	dlPath := cfgCopy.MediaDownloadPath
	stDir := m.storeDir
	ha := m.haManaged
	cli := m.client
	m.mu.RUnlock()

	var data []byte
	var safePath string
	needLazyDownload := strings.TrimSpace(mediaPath) == ""
	if !needLazyDownload {
		var verr error
		safePath, verr = validateLocalMediaPath(mediaPath, dlPath, stDir, ha)
		if verr != nil {
			writeJSON(w, http.StatusForbidden, map[string]interface{}{"ok": false, "details": verr.Error()})
			return
		}
		var rerr error
		data, rerr = os.ReadFile(safePath)
		if rerr != nil {
			needLazyDownload = true
		}
	}

	if needLazyDownload {
		if strings.TrimSpace(mediaMetaJSON) == "" || cli == nil || !cli.IsConnected() || !cli.IsLoggedIn() {
			writeJSON(w, http.StatusNotFound, map[string]interface{}{"ok": false, "details": "media file missing on disk and unavailable for download"})
			return
		}
		dlMsg, meta, derr := buildDownloadableFromMeta(mediaMetaJSON)
		if derr != nil {
			writeJSON(w, http.StatusNotFound, map[string]interface{}{"ok": false, "details": derr.Error()})
			return
		}
		dctx, dcancel := context.WithTimeout(r.Context(), 30*time.Second)
		raw, dlErr := cli.Download(dctx, dlMsg)
		dcancel()
		if dlErr != nil || len(raw) == 0 {
			writeJSON(w, http.StatusBadGateway, map[string]interface{}{"ok": false, "details": fmt.Sprintf("lazy media download failed: %v", dlErr)})
			return
		}
		data = raw
		if strings.TrimSpace(mimeType) == "" {
			mimeType = meta.Mimetype
		}
		if strings.TrimSpace(fname) == "" {
			fname = meta.Filename
		}
		if cacheDir := effectiveMediaDir(cfgCopy, stDir); cacheDir != "" {
			if savedPath, savedName, serr := saveMediaToCache(cacheDir, msgID, fname, mimeType, defaultExtForMime(mimeType), data); serr == nil {
				safePath = savedPath
				if strings.TrimSpace(fname) == "" {
					fname = savedName
				}
				_ = m.meta.UpdateMessageMediaPath(m.AccountID(), msgID, savedPath, fname, mimeType)
			}
		}
	}

	if strings.TrimSpace(mimeType) == "" && safePath != "" {
		mimeType = mime.TypeByExtension(filepath.Ext(safePath))
	}
	if strings.TrimSpace(mimeType) == "" {
		mimeType = http.DetectContentType(data)
	}
	if strings.TrimSpace(fname) == "" && safePath != "" {
		fname = filepath.Base(safePath)
	}
	if strings.TrimSpace(fname) == "" {
		fname = msgID + defaultExtForMime(mimeType)
	}

	if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("format")), "mp3") &&
		strings.HasPrefix(strings.ToLower(mimeType), "audio/") &&
		!strings.Contains(strings.ToLower(mimeType), "mpeg") {
		sidecar := ""
		if safePath != "" {
			sidecar = safePath + ".mp3"
		}
		var mp3Data []byte
		if sidecar != "" {
			if cachedMP3, cerr := os.ReadFile(sidecar); cerr == nil && len(cachedMP3) > 0 {
				mp3Data = cachedMP3
			}
		}
		if len(mp3Data) == 0 {
			inExt := filepath.Ext(safePath)
			if inExt == "" {
				inExt = defaultExtForMime(mimeType)
			}
			if converted, terr := transcodeToMP3(r.Context(), data, inExt); terr == nil && len(converted) > 0 {
				mp3Data = converted
				if sidecar != "" {
					_ = os.WriteFile(sidecar, mp3Data, 0644)
				}
			} else if terr != nil {
				m.logs.Add("warn", fmt.Sprintf("MP3 fallback transcode failed for %s: %v", msgID, terr))
			}
		}
		if len(mp3Data) > 0 {
			data = mp3Data
			mimeType = "audio/mpeg"
			base := strings.TrimSuffix(fname, filepath.Ext(fname))
			if base == "" {
				base = msgID
			}
			fname = base + ".mp3"
		}
	}

	if strings.HasPrefix(strings.ToLower(mimeType), "audio/ogg") {
		mimeType = "audio/ogg"
	}

	fname = strings.ReplaceAll(fname, `"`, "")
	w.Header().Set("Content-Type", mimeType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s"`, fname))
	w.Header().Set("Cache-Control", "private, max-age=3600")
	http.ServeContent(w, r, fname, time.Time{}, bytes.NewReader(data))
}

func (m *BridgeManager) handleMessageByID(w http.ResponseWriter, r *http.Request) {
	if !m.checkAPIKey(r, false) {
		writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"ok": false, "details": "Invalid or missing API Key"})
		return
	}
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/messages/")
	parts := strings.Split(strings.Trim(trimmed, "/"), "/")
	if len(parts) != 2 || parts[1] != "transcript" {
		writeJSON(w, http.StatusNotFound, map[string]interface{}{"ok": false, "details": "unsupported message endpoint"})
		return
	}
	msgID, err := url.PathUnescape(parts[0])
	if err != nil {
		msgID = parts[0]
	}
	msgID = strings.TrimSpace(msgID)
	if msgID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "message_id is required"})
		return
	}

	switch r.Method {
	case http.MethodGet:
		tr, gerr := m.meta.GetMessageTranscript(m.AccountID(), msgID)
		if gerr != nil {
			if gerr == sql.ErrNoRows {
				writeJSON(w, http.StatusNotFound, map[string]interface{}{"ok": false, "details": "message not found"})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]interface{}{"ok": false, "details": gerr.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ok":         true,
			"message_id": msgID,
			"transcript": tr,
			"cached":     strings.TrimSpace(tr) != "",
		})
	case http.MethodPost, http.MethodPut, http.MethodPatch:
		var req struct {
			Transcript string `json:"transcript"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "Invalid JSON body"})
			return
		}
		clean := strings.TrimSpace(req.Transcript)
		if len(clean) > 32000 {
			clean = clean[:32000]
		}
		if err := m.meta.SetMessageTranscript(m.AccountID(), msgID, clean); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]interface{}{"ok": false, "details": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ok":         true,
			"message_id": msgID,
			"transcript": clean,
		})
	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

type StatusPrivacyMember struct {
	JID       string `json:"jid"`
	Phone     string `json:"phone,omitempty"`
	Name      string `json:"name,omitempty"`
	IsGroup   bool   `json:"-"`
	IsChannel bool   `json:"-"`
}

type StatusPrivacySettingSummary struct {
	Mode      string                `json:"mode"`
	IsDefault bool                  `json:"is_default"`
	Count     int                   `json:"count"`
	Entries   []StatusPrivacyMember `json:"entries"`
}

type StatusPrivacyListAudit struct {
	ListName            string                `json:"list_name"`
	ListID              string                `json:"list_id,omitempty"`
	ListFound           bool                  `json:"list_found"`
	Mode                string                `json:"mode"`
	TotalContactsInList int                   `json:"total_contacts_in_list"`
	ExcludedCount       int                   `json:"excluded_count"`
	VisibleCount        int                   `json:"visible_count"`
	SkippedGroups       int                   `json:"skipped_groups"`
	ExcludedContacts    []StatusPrivacyMember `json:"excluded_contacts"`
	VisibleContacts     []StatusPrivacyMember `json:"visible_contacts"`
}

func auditStatusPrivacyAgainstList(
	mode types.StatusPrivacyType,
	privacyEntries []StatusPrivacyMember,
	listName string,
	listID string,
	listFound bool,
	listMembers []StatusPrivacyMember,
) StatusPrivacyListAudit {
	audit := StatusPrivacyListAudit{
		ListName:         listName,
		ListID:           listID,
		ListFound:        listFound,
		Mode:             string(mode),
		ExcludedContacts: []StatusPrivacyMember{},
		VisibleContacts:  []StatusPrivacyMember{},
	}
	if !listFound {
		return audit
	}

	inListByJID := make(map[string]bool, len(privacyEntries))
	inListByPhone := make(map[string]bool, len(privacyEntries))
	for _, pe := range privacyEntries {
		if j := strings.ToLower(strings.TrimSpace(pe.JID)); j != "" {
			inListByJID[j] = true
		}
		if p := strings.TrimSpace(pe.Phone); p != "" {
			inListByPhone[p] = true
		}
	}

	for _, member := range listMembers {
		if member.IsGroup || member.IsChannel || strings.HasSuffix(member.JID, "@g.us") || strings.HasSuffix(member.JID, "@newsletter") {
			audit.SkippedGroups++
			continue
		}
		audit.TotalContactsInList++
		matched := inListByJID[strings.ToLower(strings.TrimSpace(member.JID))] ||
			(member.Phone != "" && inListByPhone[strings.TrimSpace(member.Phone)])

		isExcluded := false
		switch mode {
		case types.StatusPrivacyTypeBlacklist:
			isExcluded = matched
		case types.StatusPrivacyTypeWhitelist:
			isExcluded = !matched
		default: // contacts
			isExcluded = false
		}
		if isExcluded {
			audit.ExcludedContacts = append(audit.ExcludedContacts, member)
		} else {
			audit.VisibleContacts = append(audit.VisibleContacts, member)
		}
	}
	audit.ExcludedCount = len(audit.ExcludedContacts)
	audit.VisibleCount = len(audit.VisibleContacts)
	return audit
}

func (m *BridgeManager) handleStatusPrivacy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !m.checkAPIKey(r, false) {
		writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"ok": false, "details": "Invalid or missing API Key"})
		return
	}

	m.mu.RLock()
	cli := m.client
	m.mu.RUnlock()
	if cli == nil || !cli.IsConnected() || !cli.IsLoggedIn() {
		writeJSON(w, http.StatusBadGateway, map[string]interface{}{"ok": false, "details": "WhatsApp is not connected"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()

	settings, err := cli.GetStatusPrivacy(ctx)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]interface{}{"ok": false, "details": fmt.Sprintf("Failed to fetch status privacy: %v", err)})
		return
	}
	if len(settings) == 0 {
		settings = []types.StatusPrivacy{{Type: types.StatusPrivacyTypeContacts, IsDefault: true}}
	}

	// Build name index from contacts & local meta chats
	nameByJID := make(map[string]string)
	if m.meta != nil {
		if chats, cerr := m.meta.ListChats(m.AccountID(), 2000); cerr == nil {
			for _, ch := range chats {
				if strings.TrimSpace(ch.Name) != "" {
					nameByJID[strings.ToLower(ch.ChatJID)] = strings.TrimSpace(ch.Name)
				}
			}
		}
	}
	if cli.Store != nil && cli.Store.Contacts != nil {
		if allContacts, cerr := cli.Store.Contacts.GetAllContacts(ctx); cerr == nil {
			for rawJID, info := range allContacts {
				disp := firstNonEmpty(info.FullName, info.FirstName, info.BusinessName, info.PushName)
				if disp == "" {
					continue
				}
				norm := normalizeChatJID(ctx, cli, rawJID.String(), "")
				if !norm.IsEmpty() {
					nameByJID[strings.ToLower(norm.ToNonAD().String())] = disp
				}
				nameByJID[strings.ToLower(rawJID.ToNonAD().String())] = disp
			}
		}
	}

	resolveMember := func(rawJID types.JID) StatusPrivacyMember {
		norm := normalizeChatJID(ctx, cli, rawJID.String(), "")
		if norm.IsEmpty() {
			norm = rawJID.ToNonAD()
		} else {
			norm = norm.ToNonAD()
		}
		jStr := norm.String()
		phone := ""
		if norm.Server == types.DefaultUserServer {
			phone = norm.User
		}
		name := nameByJID[strings.ToLower(jStr)]
		if name == "" {
			name = nameByJID[strings.ToLower(rawJID.ToNonAD().String())]
		}
		if name == "" {
			name = firstNonEmpty(phone, norm.User)
		}
		return StatusPrivacyMember{
			JID:   jStr,
			Phone: phone,
			Name:  name,
		}
	}

	summaries := make([]StatusPrivacySettingSummary, 0, len(settings))
	for _, st := range settings {
		entries := make([]StatusPrivacyMember, 0, len(st.List))
		seen := make(map[string]bool, len(st.List))
		for _, j := range st.List {
			if j.IsEmpty() {
				continue
			}
			mem := resolveMember(j)
			key := strings.ToLower(mem.JID)
			if seen[key] {
				continue
			}
			seen[key] = true
			entries = append(entries, mem)
		}
		sort.Slice(entries, func(i, j int) bool {
			return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
		})
		summaries = append(summaries, StatusPrivacySettingSummary{
			Mode:      string(st.Type),
			IsDefault: st.IsDefault,
			Count:     len(entries),
			Entries:   entries,
		})
	}

	primary := summaries[0]
	resp := map[string]interface{}{
		"ok":           true,
		"mode":         primary.Mode,
		"is_default":   primary.IsDefault,
		"count":        primary.Count,
		"entries":      primary.Entries,
		"all_settings": summaries,
		"note":         "WhatsApp only allows modifying global Status privacy from the primary phone (Settings -> Privacy -> Status).",
	}

	if listQuery := strings.TrimSpace(r.URL.Query().Get("list_name")); listQuery != "" && m.meta != nil {
		lists, _ := m.meta.ListChatLists(m.AccountID())
		matchedID := ""
		matchedName := listQuery
		for _, l := range lists {
			if strings.EqualFold(strings.TrimSpace(l.Name), listQuery) || strings.EqualFold(strings.TrimSpace(l.ListID), listQuery) {
				matchedID = l.ListID
				matchedName = firstNonEmpty(strings.TrimSpace(l.Name), l.ListID)
				break
			}
		}

		var listMembers []StatusPrivacyMember
		if matchedID != "" {
			chats, _ := m.meta.ListChats(m.AccountID(), 2000)
			for _, ch := range chats {
				hasList := false
				for _, lid := range ch.ListIDs {
					if lid == matchedID {
						hasList = true
						break
					}
				}
				if !hasList {
					continue
				}
				parsedJID, perr := types.ParseJID(ch.ChatJID)
				mem := StatusPrivacyMember{
					JID:       ch.ChatJID,
					Name:      strings.TrimSpace(ch.Name),
					IsGroup:   ch.IsGroup,
					IsChannel: ch.IsChannel,
				}
				if perr == nil && !ch.IsGroup && !ch.IsChannel {
					res := resolveMember(parsedJID)
					mem.JID = res.JID
					mem.Phone = res.Phone
					mem.Name = firstNonEmpty(strings.TrimSpace(ch.Name), res.Name)
				}
				listMembers = append(listMembers, mem)
			}
			sort.Slice(listMembers, func(i, j int) bool {
				return strings.ToLower(listMembers[i].Name) < strings.ToLower(listMembers[j].Name)
			})
		}

		audit := auditStatusPrivacyAgainstList(
			settings[0].Type,
			primary.Entries,
			matchedName,
			matchedID,
			matchedID != "",
			listMembers,
		)
		resp["list_audit"] = audit
	}

	writeJSON(w, http.StatusOK, resp)
}

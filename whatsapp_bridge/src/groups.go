package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
	"unicode"

	"go.mau.fi/whatsmeow/types"
)

type ChatSummary struct {
	ID               string `json:"id"`
	JID              string `json:"jid"`
	Name             string `json:"name"`
	Type             string `json:"type"` // "group" or "channel"
	ParticipantCount int    `json:"participant_count"`
	IsAdmin          bool   `json:"is_admin"`
	Topic            string `json:"topic,omitempty"`
}

func (m *BridgeManager) invalidateGroupsCache() {
	m.mu.Lock()
	m.groupsFetchedAt = time.Time{}
	m.mu.Unlock()
}

func (m *BridgeManager) ListGroups(ctx context.Context, forceRefresh bool) ([]ChatSummary, error) {
	m.mu.RLock()
	cli := m.client
	cached := m.groupsCache
	fetchedAt := m.groupsFetchedAt
	m.mu.RUnlock()

	if !forceRefresh && len(cached) > 0 && time.Since(fetchedAt) < 60*time.Second {
		out := make([]ChatSummary, len(cached))
		copy(out, cached)
		return out, nil
	}

	if cli == nil || !cli.IsConnected() || !cli.IsLoggedIn() {
		return nil, fmt.Errorf("not connected to WhatsApp")
	}

	ownJID := cli.Store.GetJID()
	ownLID := cli.Store.GetLID()

	gctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	groups, err := cli.GetJoinedGroups(gctx)
	if err != nil {
		return nil, fmt.Errorf("get joined groups: %w", err)
	}

	summaries := make([]ChatSummary, 0, len(groups)+4)
	for _, g := range groups {
		isAdmin := false
		for _, p := range g.Participants {
			matchSelf := (ownJID.User != "" && (p.JID.User == ownJID.User || p.PhoneNumber.User == ownJID.User)) ||
				(ownLID.User != "" && (p.JID.User == ownLID.User || p.LID.User == ownLID.User))
			if matchSelf && (p.IsAdmin || p.IsSuperAdmin) {
				isAdmin = true
				break
			}
		}
		summaries = append(summaries, ChatSummary{
			ID:               g.JID.User,
			JID:              g.JID.String(),
			Name:             g.Name,
			Type:             "group",
			ParticipantCount: len(g.Participants),
			IsAdmin:          isAdmin,
			Topic:            g.Topic,
		})
	}

	// Best-effort fetch of subscribed channels / newsletters
	nctx, ncancel := context.WithTimeout(ctx, 10*time.Second)
	newsletters, nerr := cli.GetSubscribedNewsletters(nctx)
	ncancel()
	if nerr != nil {
		m.logs.Add("debug", fmt.Sprintf("GetSubscribedNewsletters skipped: %v", nerr))
	} else {
		for _, nl := range newsletters {
			name := strings.TrimSpace(nl.ThreadMeta.Name.Text)
			if name == "" {
				name = nl.ID.User
			}
			isAdmin := nl.ViewerMeta != nil && (strings.EqualFold(string(nl.ViewerMeta.Role), "ADMIN") || strings.EqualFold(string(nl.ViewerMeta.Role), "OWNER"))
			summaries = append(summaries, ChatSummary{
				ID:               nl.ID.User,
				JID:              nl.ID.String(),
				Name:             name,
				Type:             "channel",
				ParticipantCount: nl.ThreadMeta.SubscriberCount,
				IsAdmin:          isAdmin,
				Topic:            nl.ThreadMeta.Description.Text,
			})
		}
	}

	m.mu.Lock()
	m.groupsCache = summaries
	m.groupsFetchedAt = time.Now()
	m.mu.Unlock()

	return summaries, nil
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func (m *BridgeManager) lookupGroupByName(ctx context.Context, name string) (types.JID, string, bool) {
	needle := strings.ToLower(strings.TrimSpace(name))
	if needle == "" {
		return types.JID{}, "", false
	}
	for pass := 0; pass < 2; pass++ {
		force := pass == 1
		list, err := m.ListGroups(ctx, force)
		if err != nil {
			return types.JID{}, "", false
		}
		for _, g := range list {
			if strings.ToLower(strings.TrimSpace(g.Name)) == needle {
				jid, perr := types.ParseJID(g.JID)
				if perr == nil {
					return jid, g.Name, true
				}
			}
		}
	}
	return types.JID{}, "", false
}

func containsLetter(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) {
			return true
		}
	}
	return false
}

func (m *BridgeManager) ResolveTarget(ctx context.Context, recipient, number, group, groupID string) (types.JID, string, error) {
	m.mu.RLock()
	cc := m.cfg.DefaultCountryCode
	m.mu.RUnlock()

	if gID := strings.TrimSpace(groupID); gID != "" {
		if strings.Contains(gID, "@") {
			jid, err := types.ParseJID(gID)
			if err != nil {
				return types.JID{}, "", fmt.Errorf("invalid group_id: %w", err)
			}
			return jid, jid.String(), nil
		}
		if isAllDigits(gID) {
			// Check cache first in case it's a @newsletter ID
			m.mu.RLock()
			cached := m.groupsCache
			m.mu.RUnlock()
			for _, g := range cached {
				if g.ID == gID {
					if jid, err := types.ParseJID(g.JID); err == nil {
						return jid, jid.String(), nil
					}
				}
			}
			jid := types.JID{User: gID, Server: types.GroupServer}
			return jid, jid.String(), nil
		}
		// Fallback: treat non-digit group_id as group name (matching ha-wa-bridge behavior)
		if jid, _, ok := m.lookupGroupByName(ctx, gID); ok {
			return jid, jid.String(), nil
		}
		return types.JID{}, "", fmt.Errorf("group_id or group %q not found", gID)
	}

	if gName := strings.TrimSpace(group); gName != "" {
		if strings.Contains(gName, "@") {
			jid, err := types.ParseJID(gName)
			if err != nil {
				return types.JID{}, "", fmt.Errorf("invalid group JID: %w", err)
			}
			return jid, jid.String(), nil
		}
		if jid, _, ok := m.lookupGroupByName(ctx, gName); ok {
			return jid, jid.String(), nil
		}
		return types.JID{}, "", fmt.Errorf("group %q not found", gName)
	}

	raw := strings.TrimSpace(number)
	if raw == "" {
		raw = strings.TrimSpace(recipient)
	}
	if raw == "" {
		return types.JID{}, "", fmt.Errorf("recipient, number, group, or group_id is required")
	}

	if strings.Contains(raw, "@") {
		norm := strings.ReplaceAll(raw, "@c.us", "@"+types.DefaultUserServer)
		jid, err := types.ParseJID(norm)
		if err != nil {
			return types.JID{}, "", fmt.Errorf("invalid JID: %w", err)
		}
		return jid, jid.String(), nil
	}

	if containsLetter(raw) {
		if jid, _, ok := m.lookupGroupByName(ctx, raw); ok {
			return jid, jid.String(), nil
		}
		return types.JID{}, "", fmt.Errorf("group %q not found", raw)
	}

	digits := sanitizeRecipient(raw, cc)
	if digits == "" {
		return types.JID{}, "", fmt.Errorf("invalid recipient number")
	}
	jid := types.JID{User: digits, Server: types.DefaultUserServer}
	return jid, digits, nil
}

func (m *BridgeManager) handleGroups(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !m.checkAPIKey(r, false) {
		writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"ok": false, "details": "Invalid or missing API Key"})
		return
	}
	refresh := strings.EqualFold(r.URL.Query().Get("refresh"), "true") || r.URL.Query().Get("refresh") == "1"
	list, err := m.ListGroups(r.Context(), refresh)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]interface{}{"ok": false, "details": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":         true,
		"account_id": m.AccountID(),
		"count":      len(list),
		"groups":     list,
	})
}

func (m *BridgeManager) handleGroupSubject(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !m.checkAPIKey(r, false) {
		writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"ok": false, "details": "Invalid or missing API Key"})
		return
	}
	var req struct {
		Group   string `json:"group"`
		GroupID string `json:"group_id"`
		Subject string `json:"subject"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "Invalid JSON"})
		return
	}
	subject := strings.TrimSpace(req.Subject)
	if subject == "" {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "subject is required"})
		return
	}
	jid, _, err := m.ResolveTarget(r.Context(), "", "", req.Group, req.GroupID)
	if err != nil || jid.Server != types.GroupServer {
		msg := "valid group or group_id is required"
		if err != nil {
			msg = err.Error()
		}
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": msg})
		return
	}

	m.mu.RLock()
	cli := m.client
	m.mu.RUnlock()
	if cli == nil || !cli.IsConnected() || !cli.IsLoggedIn() {
		writeJSON(w, http.StatusBadGateway, map[string]interface{}{"ok": false, "details": "Not connected to WhatsApp"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	if err := cli.SetGroupName(ctx, jid, subject); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]interface{}{"ok": false, "details": err.Error()})
		return
	}
	m.invalidateGroupsCache()
	m.logs.Add("info", fmt.Sprintf("Updated subject of %s to %q", jid.String(), subject))
	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "group_id": jid.String(), "subject": subject})
}

func (m *BridgeManager) handleGroupPicture(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !m.checkAPIKey(r, false) {
		writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"ok": false, "details": "Invalid or missing API Key"})
		return
	}
	var req struct {
		Group       string `json:"group"`
		GroupID     string `json:"group_id"`
		MediaURL    string `json:"media_url"`
		MediaPath   string `json:"media_path"`
		MediaBase64 string `json:"media_base64"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "Invalid JSON"})
		return
	}
	jid, _, err := m.ResolveTarget(r.Context(), "", "", req.Group, req.GroupID)
	if err != nil || jid.Server != types.GroupServer {
		msg := "valid group or group_id is required"
		if err != nil {
			msg = err.Error()
		}
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": msg})
		return
	}

	var imgBytes []byte
	if strings.TrimSpace(req.MediaBase64) != "" {
		data, _, derr := decodeBase64Media(req.MediaBase64, maxGroupPictureBytes)
		if derr != nil {
			writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": derr.Error()})
			return
		}
		imgBytes = data
	} else if strings.TrimSpace(req.MediaURL) != "" {
		data, _, _, derr := downloadMediaFromURL(req.MediaURL, maxGroupPictureBytes)
		if derr != nil {
			writeJSON(w, http.StatusBadGateway, map[string]interface{}{"ok": false, "details": derr.Error()})
			return
		}
		imgBytes = data
	} else if strings.TrimSpace(req.MediaPath) != "" {
		m.mu.RLock()
		dlPath := m.cfg.MediaDownloadPath
		stDir := m.storeDir
		ha := m.haManaged
		m.mu.RUnlock()
		safePath, verr := validateLocalMediaPath(req.MediaPath, dlPath, stDir, ha)
		if verr != nil {
			writeJSON(w, http.StatusForbidden, map[string]interface{}{"ok": false, "details": verr.Error()})
			return
		}
		data, rerr := os.ReadFile(safePath)
		if rerr != nil {
			writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": rerr.Error()})
			return
		}
		if len(data) > maxGroupPictureBytes {
			writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "group picture exceeds 10MB limit"})
			return
		}
		imgBytes = data
	} else {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "media_url or media_path is required"})
		return
	}

	m.mu.RLock()
	cli := m.client
	m.mu.RUnlock()
	if cli == nil || !cli.IsConnected() || !cli.IsLoggedIn() {
		writeJSON(w, http.StatusBadGateway, map[string]interface{}{"ok": false, "details": "Not connected to WhatsApp"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	picID, err := cli.SetGroupPhoto(ctx, jid, imgBytes)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]interface{}{"ok": false, "details": err.Error()})
		return
	}
	m.logs.Add("info", fmt.Sprintf("Updated group picture for %s (picture_id=%s)", jid.String(), picID))
	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "group_id": jid.String(), "picture_id": picID})
}

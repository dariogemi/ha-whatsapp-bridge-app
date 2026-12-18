package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
)

var errAvatarNotFound = errors.New("avatar not found")

func avatarCacheDir(storeDir string) string {
	st := strings.TrimSpace(storeDir)
	if st == "" {
		return ""
	}
	return filepath.Join(st, "avatars")
}

func avatarCacheFilePath(storeDir, chatJID string) string {
	dir := avatarCacheDir(storeDir)
	if dir == "" {
		return ""
	}
	clean := safeIDRe.ReplaceAllString(strings.TrimSpace(chatJID), "_")
	if clean == "" {
		return ""
	}
	return filepath.Join(dir, clean+".jpg")
}

func (m *BridgeManager) ensureAvatarState() {
	m.avatarMu.Lock()
	if m.avatarMiss == nil {
		m.avatarMiss = make(map[string]time.Time)
	}
	if m.avatarSem == nil {
		m.avatarSem = make(chan struct{}, 4)
	}
	m.avatarMu.Unlock()
}

func (m *BridgeManager) invalidateAvatarCache(rawJID string) {
	m.mu.RLock()
	stDir := m.storeDir
	cli := m.client
	m.mu.RUnlock()

	norm := rawJID
	if parsed := normalizeChatJID(context.Background(), cli, rawJID, ""); !parsed.IsEmpty() {
		norm = parsed.String()
	}

	m.ensureAvatarState()
	m.avatarMu.Lock()
	delete(m.avatarMiss, rawJID)
	delete(m.avatarMiss, norm)
	m.avatarMu.Unlock()

	for _, candidate := range []string{rawJID, norm} {
		if p := avatarCacheFilePath(stDir, candidate); p != "" {
			_ = os.Remove(p)
		}
	}
}

func (m *BridgeManager) GetChatAvatar(ctx context.Context, rawJID string) ([]byte, string, error) {
	parsed, err := types.ParseJID(strings.TrimSpace(rawJID))
	if err != nil || parsed.IsEmpty() {
		return nil, "", errAvatarNotFound
	}

	m.mu.RLock()
	cli := m.client
	stDir := m.storeDir
	m.mu.RUnlock()

	if norm := normalizeChatJID(ctx, cli, parsed.String(), ""); !norm.IsEmpty() {
		parsed = norm
	}
	normJID := parsed.String()

	cachePath := avatarCacheFilePath(stDir, normJID)
	if cachePath != "" {
		if info, serr := os.Stat(cachePath); serr == nil && time.Since(info.ModTime()) < 24*time.Hour {
			if data, rerr := os.ReadFile(cachePath); rerr == nil && len(data) > 0 {
				return data, http.DetectContentType(data), nil
			}
		}
	}

	m.ensureAvatarState()
	m.avatarMu.Lock()
	missedAt, hasMiss := m.avatarMiss[normJID]
	sem := m.avatarSem
	m.avatarMu.Unlock()

	if hasMiss && time.Since(missedAt) < 6*time.Hour {
		return nil, "", errAvatarNotFound
	}

	if cli == nil || !cli.IsConnected() || !cli.IsLoggedIn() {
		return nil, "", errAvatarNotFound
	}

	select {
	case sem <- struct{}{}:
		defer func() { <-sem }()
	case <-ctx.Done():
		return nil, "", ctx.Err()
	}

	pctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	picInfo, picErr := cli.GetProfilePictureInfo(pctx, parsed, &whatsmeow.GetProfilePictureParams{Preview: true})
	cancel()

	if picErr != nil && parsed.Server == types.GroupServer && strings.Contains(picErr.Error(), "401") {
		pctx2, cancel2 := context.WithTimeout(ctx, 10*time.Second)
		picInfo, picErr = cli.GetProfilePictureInfo(pctx2, parsed, &whatsmeow.GetProfilePictureParams{Preview: true, IsCommunity: true})
		cancel2()
	}

	if picErr != nil || picInfo == nil || strings.TrimSpace(picInfo.URL) == "" {
		m.avatarMu.Lock()
		m.avatarMiss[normJID] = time.Now()
		m.avatarMu.Unlock()
		return nil, "", errAvatarNotFound
	}

	req, rerr := http.NewRequestWithContext(ctx, http.MethodGet, picInfo.URL, nil)
	if rerr != nil {
		return nil, "", errAvatarNotFound
	}
	httpClient := &http.Client{Timeout: 10 * time.Second}
	resp, derr := httpClient.Do(req)
	if derr != nil {
		return nil, "", errAvatarNotFound
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, "", errAvatarNotFound
	}
	data, readErr := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if readErr != nil || len(data) == 0 {
		return nil, "", errAvatarNotFound
	}

	contentType := strings.TrimSpace(strings.Split(resp.Header.Get("Content-Type"), ";")[0])
	if contentType == "" || !strings.HasPrefix(strings.ToLower(contentType), "image/") {
		contentType = http.DetectContentType(data)
	}

	if cachePath != "" {
		if os.MkdirAll(filepath.Dir(cachePath), 0755) == nil {
			_ = os.WriteFile(cachePath, data, 0644)
		}
	}

	return data, contentType, nil
}

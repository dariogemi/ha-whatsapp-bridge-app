package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	waE2E "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

type SendResult struct {
	OK        bool   `json:"ok"`
	MessageID string `json:"message_id,omitempty"`
	ChatJID   string `json:"chat_jid,omitempty"`
	Details   string `json:"details"`
}

type SendOptions struct {
	Mentions      []string
	ReplyToID     string
	ReplyToSender string
	GifPlayback   bool
	ViewOnce      bool
	Typing        *bool
	Expiration    uint32
}

type sendMessageRequest struct {
	Recipient     string   `json:"recipient"`
	Number        string   `json:"number"`
	Group         string   `json:"group"`
	GroupID       string   `json:"group_id"`
	Message       string   `json:"message"`
	MediaURL      string   `json:"media_url"`
	MediaPath     string   `json:"media_path"`
	MediaBase64   string   `json:"media_base64"`
	MimeType      string   `json:"mime_type"`
	Filename      string   `json:"filename"`
	Mentions      []string `json:"mentions"`
	ReplyTo       string   `json:"reply_to"`
	ReplyToSender string   `json:"reply_to_sender"`
	GifPlayback   bool     `json:"gif_playback"`
	ViewOnce      bool     `json:"view_once"`
	Typing        *bool    `json:"typing"`
	Expiration    uint32   `json:"expiration"`
	AccountID     string   `json:"account_id"`
}

type pollRequest struct {
	Recipient            string   `json:"recipient"`
	Number               string   `json:"number"`
	Group                string   `json:"group"`
	GroupID              string   `json:"group_id"`
	Question             string   `json:"question"`
	Message              string   `json:"message"`
	Options              []string `json:"options"`
	AllowMultipleAnswers bool     `json:"allow_multiple_answers"`
	SelectableCount      int      `json:"selectable_count"`
	ActionIDs            []string `json:"action_ids"`
	AccountID            string   `json:"account_id"`
}

type reactRequest struct {
	Recipient string `json:"recipient"`
	Number    string `json:"number"`
	Group     string `json:"group"`
	GroupID   string `json:"group_id"`
	MessageID string `json:"message_id"`
	Emoji     string `json:"emoji"`
	Sender    string `json:"sender"`
	AccountID string `json:"account_id"`
}

type editRequest struct {
	Recipient string `json:"recipient"`
	Number    string `json:"number"`
	Group     string `json:"group"`
	GroupID   string `json:"group_id"`
	MessageID string `json:"message_id"`
	Message   string `json:"message"`
	AccountID string `json:"account_id"`
}

type revokeRequest struct {
	Recipient string `json:"recipient"`
	Number    string `json:"number"`
	Group     string `json:"group"`
	GroupID   string `json:"group_id"`
	MessageID string `json:"message_id"`
	Sender    string `json:"sender"`
	AccountID string `json:"account_id"`
}

func downloadMediaFromURL(rawURL string, maxBytes int64) ([]byte, string, string, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, "", "", fmt.Errorf("Invalid media_url")
	}
	hc := &http.Client{
		Timeout:   60 * time.Second,
		Transport: &http.Transport{Proxy: nil},
	}
	resp, err := hc.Get(rawURL)
	if err != nil {
		return nil, "", "", fmt.Errorf("Failed to download media_url: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", "", fmt.Errorf("media_url returned HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, "", "", fmt.Errorf("Failed reading media_url: %v", err)
	}
	if int64(len(data)) > maxBytes {
		return nil, "", "", fmt.Errorf("media_url exceeds %dMB limit", maxBytes/(1024*1024))
	}
	return data, resp.Header.Get("Content-Type"), filepath.Base(u.Path), nil
}

func (m *BridgeManager) loadOutboundMedia(mediaURL, mediaPath, filename string) ([]byte, string, string, error) {
	cleanFilename := strings.TrimSpace(filename)
	if rawURL := strings.TrimSpace(mediaURL); rawURL != "" {
		data, mimeType, urlName, err := downloadMediaFromURL(rawURL, maxDownloadBytes)
		if err != nil {
			return nil, "", "", err
		}
		if cleanFilename == "" {
			cleanFilename = urlName
		}
		return data, mimeType, cleanFilename, nil
	}
	if rawPath := strings.TrimSpace(mediaPath); rawPath != "" {
		m.mu.RLock()
		dlPath := m.cfg.MediaDownloadPath
		stDir := m.storeDir
		ha := m.haManaged
		m.mu.RUnlock()
		safePath, err := validateLocalMediaPath(rawPath, dlPath, stDir, ha)
		if err != nil {
			return nil, "", "", err
		}
		data, err := os.ReadFile(safePath)
		if err != nil {
			return nil, "", "", err
		}
		if int64(len(data)) > maxDownloadBytes {
			return nil, "", "", fmt.Errorf("media_path exceeds %dMB limit", maxDownloadBytes/(1024*1024))
		}
		if cleanFilename == "" {
			cleanFilename = filepath.Base(strings.ReplaceAll(safePath, "\\", "/"))
		}
		return data, "", cleanFilename, nil
	}
	return nil, "", cleanFilename, nil
}

func decodeBase64Media(raw string, maxBytes int64) ([]byte, string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, "", fmt.Errorf("empty media_base64")
	}
	mimeType := ""
	b64Part := trimmed
	if strings.HasPrefix(strings.ToLower(trimmed), "data:") {
		if commaIdx := strings.Index(trimmed, ","); commaIdx > 5 {
			header := trimmed[5:commaIdx]
			b64Part = trimmed[commaIdx+1:]
			mimeType = strings.TrimSuffix(header, ";base64")
			if semiIdx := strings.Index(mimeType, ";"); semiIdx > 0 && !strings.Contains(mimeType, "codecs") {
				mimeType = mimeType[:semiIdx]
			}
		}
	}
	b64Part = strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' || r == ' ' || r == '\t' {
			return -1
		}
		return r
	}, b64Part)
	decoded, err := base64.StdEncoding.DecodeString(b64Part)
	if err != nil {
		decoded, err = base64.RawStdEncoding.DecodeString(b64Part)
		if err != nil {
			return nil, "", fmt.Errorf("invalid media_base64: %v", err)
		}
	}
	if maxBytes > 0 && int64(len(decoded)) > maxBytes {
		return nil, "", fmt.Errorf("media_base64 exceeds %dMB limit", maxBytes/(1024*1024))
	}
	return decoded, mimeType, nil
}

func (m *BridgeManager) loadOutboundMediaWithBase64(mediaURL, mediaPath, mediaBase64, filename string) ([]byte, string, string, error) {
	if strings.TrimSpace(mediaBase64) != "" {
		data, mimeType, err := decodeBase64Media(mediaBase64, 15*1024*1024)
		if err != nil {
			return nil, "", "", err
		}
		cleanName := strings.TrimSpace(filename)
		if cleanName == "" {
			cleanName = "attachment"
			low := strings.ToLower(mimeType)
			switch {
			case strings.Contains(low, "png"):
				cleanName += ".png"
			case strings.Contains(low, "jpeg"), strings.Contains(low, "jpg"):
				cleanName += ".jpg"
			case strings.Contains(low, "ogg"):
				cleanName += ".ogg"
			case strings.Contains(low, "mp4"):
				cleanName += ".mp4"
			case strings.Contains(low, "pdf"):
				cleanName += ".pdf"
			}
		}
		return data, mimeType, cleanName, nil
	}
	return m.loadOutboundMedia(mediaURL, mediaPath, filename)
}

func buildContextInfo(mentions []string, replyToID, replyToSender, defaultCC string, text *string, expiration uint32) *waE2E.ContextInfo {
	var mentionedJIDs []string
	for _, raw := range mentions {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		trimmed = strings.ReplaceAll(trimmed, "@c.us", "@"+types.DefaultUserServer)
		digits := strings.Split(trimmed, "@")[0]
		digits = nonDigitRe.ReplaceAllString(digits, "")
		if digits == "" {
			continue
		}
		digits = sanitizeRecipient(digits, defaultCC)
		jidStr := digits + "@" + types.DefaultUserServer
		if strings.Contains(trimmed, "@") {
			jidStr = trimmed
		}
		mentionedJIDs = append(mentionedJIDs, jidStr)
		if text != nil {
			tag := "@" + digits
			if !strings.Contains(*text, tag) {
				if strings.TrimSpace(*text) == "" {
					*text = tag
				} else {
					*text = strings.TrimSpace(*text) + " " + tag
				}
			}
		}
	}

	replyID := strings.TrimSpace(replyToID)
	if len(mentionedJIDs) == 0 && replyID == "" && expiration == 0 {
		return nil
	}

	ci := &waE2E.ContextInfo{}
	if len(mentionedJIDs) > 0 {
		ci.MentionedJID = mentionedJIDs
	}
	if replyID != "" {
		ci.StanzaID = proto.String(replyID)
		if sender := strings.TrimSpace(replyToSender); sender != "" {
			if !strings.Contains(sender, "@") {
				sender = sanitizeRecipient(sender, defaultCC) + "@" + types.DefaultUserServer
			}
			ci.Participant = proto.String(sender)
		}
	}
	if expiration > 0 {
		ci.Expiration = proto.Uint32(expiration)
	}
	return ci
}

func (m *BridgeManager) sendMediaBytes(ctx context.Context, recipientJID types.JID, message, filename, mimeType string, mediaData []byte, opts SendOptions) SendResult {
	m.mu.RLock()
	cli := m.client
	cc := m.cfg.DefaultCountryCode
	defaultTyping := m.cfg.TypingSimulation
	m.mu.RUnlock()

	if cli == nil || !cli.IsConnected() || !cli.IsLoggedIn() {
		return SendResult{OK: false, Details: "Not connected to WhatsApp"}
	}

	typingEnabled := defaultTyping
	if opts.Typing != nil {
		typingEnabled = *opts.Typing
	}

	textCopy := message
	ctxInfo := buildContextInfo(opts.Mentions, opts.ReplyToID, opts.ReplyToSender, cc, &textCopy, opts.Expiration)

	msg := &waE2E.Message{}
	isAudio := false
	savedName := strings.TrimSpace(filename)

	if len(mediaData) > 0 {
		cleanName := filepath.Base(strings.ReplaceAll(strings.TrimSpace(filename), "\\", "/"))
		if cleanName == "." || cleanName == "/" || cleanName == "" {
			cleanName = "archivo"
		}
		savedName = cleanName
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
			// WhatsApp rejects GIFs sent as ImageMessage; deliver as document
			waType, baseMime = whatsmeow.MediaDocument, "image/gif"
		case ext == ".mp4" || baseMime == "video/mp4":
			waType, baseMime = whatsmeow.MediaVideo, "video/mp4"
		case ext == ".ogg" || ext == ".opus" || baseMime == "audio/ogg":
			waType, baseMime = whatsmeow.MediaAudio, "audio/ogg; codecs=opus"
			isAudio = true
		case isAudioCandidate(ext, baseMime, cleanName):
			if oggData, terr := transcodeToOggOpus(ctx, mediaData, ext); terr == nil && len(oggData) > 0 {
				mediaData = oggData
				waType, baseMime = whatsmeow.MediaAudio, "audio/ogg; codecs=opus"
				isAudio = true
				baseStem := strings.TrimSuffix(cleanName, filepath.Ext(cleanName))
				if baseStem == "" {
					baseStem = "voice_note"
				}
				cleanName = baseStem + ".ogg"
				savedName = cleanName
			} else {
				if terr != nil {
					m.logs.Add("warn", fmt.Sprintf("Audio PTT transcode skipped (%s): %v", cleanName, terr))
				}
				switch ext {
				case ".mp3", ".m4a", ".aac", ".wav":
					waType = whatsmeow.MediaAudio
					if baseMime == "" {
						if ext == ".mp3" {
							baseMime = "audio/mpeg"
						} else if ext == ".m4a" || ext == ".aac" {
							baseMime = "audio/mp4"
						} else {
							baseMime = "audio/wav"
						}
					}
					isAudio = true
				default:
					waType = whatsmeow.MediaDocument
					if baseMime == "" {
						baseMime = "audio/webm"
					}
				}
			}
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

		uctx, ucancel := context.WithTimeout(ctx, 60*time.Second)
		var resp whatsmeow.UploadResponse
		var err error
		if recipientJID.Server == types.NewsletterServer {
			resp, err = cli.UploadNewsletter(uctx, mediaData, waType)
		} else {
			resp, err = cli.Upload(uctx, mediaData, waType)
		}
		ucancel()
		if err != nil {
			m.recordFailedSend()
			return SendResult{OK: false, Details: fmt.Sprintf("Media upload failed: %v", err)}
		}

		switch waType {
		case whatsmeow.MediaImage:
			im := &waE2E.ImageMessage{
				Caption:       proto.String(textCopy),
				Mimetype:      proto.String(baseMime),
				URL:           &resp.URL,
				DirectPath:    &resp.DirectPath,
				MediaKey:      resp.MediaKey,
				FileEncSHA256: resp.FileEncSHA256,
				FileSHA256:    resp.FileSHA256,
				FileLength:    &resp.FileLength,
				ContextInfo:   ctxInfo,
			}
			if opts.ViewOnce {
				im.ViewOnce = proto.Bool(true)
			}
			msg.ImageMessage = im
		case whatsmeow.MediaVideo:
			vm := &waE2E.VideoMessage{
				Caption:       proto.String(textCopy),
				Mimetype:      proto.String(baseMime),
				URL:           &resp.URL,
				DirectPath:    &resp.DirectPath,
				MediaKey:      resp.MediaKey,
				FileEncSHA256: resp.FileEncSHA256,
				FileSHA256:    resp.FileSHA256,
				FileLength:    &resp.FileLength,
				ContextInfo:   ctxInfo,
			}
			if opts.GifPlayback {
				vm.GifPlayback = proto.Bool(true)
			}
			if opts.ViewOnce {
				vm.ViewOnce = proto.Bool(true)
			}
			msg.VideoMessage = vm
		case whatsmeow.MediaAudio:
			secs, wf := analyzeOggOpus(mediaData)
			msg.AudioMessage = &waE2E.AudioMessage{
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
				ContextInfo:   ctxInfo,
			}
		default:
			msg.DocumentMessage = &waE2E.DocumentMessage{
				Title:         proto.String(cleanName),
				FileName:      proto.String(cleanName),
				Caption:       proto.String(textCopy),
				Mimetype:      proto.String(baseMime),
				URL:           &resp.URL,
				DirectPath:    &resp.DirectPath,
				MediaKey:      resp.MediaKey,
				FileEncSHA256: resp.FileEncSHA256,
				FileSHA256:    resp.FileSHA256,
				FileLength:    &resp.FileLength,
				ContextInfo:   ctxInfo,
			}
		}
	} else if ctxInfo != nil {
		msg.ExtendedTextMessage = &waE2E.ExtendedTextMessage{
			Text:        proto.String(textCopy),
			ContextInfo: ctxInfo,
		}
	} else {
		msg.Conversation = proto.String(textCopy)
	}

	maybeSimulateTyping(ctx, cli, recipientJID, isAudio, typingEnabled)

	sctx, scancel := context.WithTimeout(ctx, 30*time.Second)
	sendResp, err := cli.SendMessage(sctx, recipientJID, msg)
	scancel()
	if err != nil {
		m.recordFailedSend()
		return SendResult{OK: false, Details: fmt.Sprintf("SendMessage failed: %v", err)}
	}

	m.recordSuccessfulSend()
	target := recipientJID.String()
	m.logs.Add("info", fmt.Sprintf("Sent message id=%s to %s (media=%v)", sendResp.ID, target, len(mediaData) > 0))

	outType := "text"
	outMime := mimeType
	if len(mediaData) > 0 {
		switch {
		case msg.ImageMessage != nil:
			outType = "image"
			outMime = msg.ImageMessage.GetMimetype()
		case msg.VideoMessage != nil:
			outType = "video"
			outMime = msg.VideoMessage.GetMimetype()
		case msg.AudioMessage != nil:
			outType = "audio"
			outMime = msg.AudioMessage.GetMimetype()
		default:
			outType = "document"
			if msg.DocumentMessage != nil {
				outMime = msg.DocumentMessage.GetMimetype()
			}
		}
	}
	isGroup := recipientJID.Server == types.GroupServer
	isChannel := recipientJID.Server == types.NewsletterServer
	chatName := m.resolveChatName(ctx, recipientJID)
	nowTS := time.Now().Unix()

	savedPath := ""
	if len(mediaData) > 0 {
		m.mu.RLock()
		cfgCopy := m.cfg
		stDir := m.storeDir
		m.mu.RUnlock()
		if dlDir := effectiveMediaDir(cfgCopy, stDir); dlDir != "" {
			if p, sName, serr := saveMediaToCache(dlDir, string(sendResp.ID), savedName, outMime, defaultExtForMime(outMime), mediaData); serr == nil {
				savedPath = p
				if savedName == "" {
					savedName = sName
				}
			}
		}
	}

	if m.meta != nil {
		_ = m.meta.UpsertChatMessage(StoredChatMessage{
			AccountID:     m.AccountID(),
			MessageID:     string(sendResp.ID),
			ChatJID:       target,
			Sender:        "",
			Body:          textCopy,
			MsgType:       outType,
			FromMe:        true,
			Timestamp:     nowTS,
			HasMedia:      len(mediaData) > 0,
			MediaPath:     savedPath,
			MediaFilename: savedName,
			MediaMimetype: outMime,
			ReplyToID:     opts.ReplyToID,
			ChatName:      chatName,
			IsGroup:       isGroup,
			IsChannel:     isChannel,
		})
	}
	if m.hub != nil {
		sentPayload := map[string]interface{}{
			"message_id": string(sendResp.ID),
			"chat_jid":   target,
			"from":       target,
			"body":       textCopy,
			"type":       outType,
			"from_me":    true,
			"is_group":   isGroup,
			"is_channel": isChannel,
			"chat_name":  chatName,
			"timestamp":  nowTS,
			"has_media":  len(mediaData) > 0,
		}
		if savedName != "" {
			sentPayload["media_filename"] = savedName
		}
		if outMime != "" {
			sentPayload["media_mimetype"] = outMime
		}
		if opts.ReplyToID != "" {
			sentPayload["reply_to"] = opts.ReplyToID
		}
		m.hub.Broadcast("message_sent", m.AccountID(), sentPayload)
	}

	return SendResult{
		OK:        true,
		MessageID: string(sendResp.ID),
		ChatJID:   target,
		Details:   fmt.Sprintf("Message sent to %s", target),
	}
}

func (m *BridgeManager) recordSuccessfulSend() {
	m.mu.Lock()
	m.messagesSent++
	m.mu.Unlock()
}

func (m *BridgeManager) recordFailedSend() {
	m.mu.Lock()
	m.messagesFailed++
	m.mu.Unlock()
}

func applyMimeTypeHint(mimeType, hint, filename string) (string, string) {
	resolvedMime := strings.TrimSpace(mimeType)
	if resolvedMime == "" {
		resolvedMime = strings.TrimSpace(hint)
	}
	cleanName := strings.TrimSpace(filename)
	if cleanName == "" || cleanName == "attachment" {
		low := strings.ToLower(resolvedMime)
		switch {
		case strings.Contains(low, "png"):
			cleanName = "attachment.png"
		case strings.Contains(low, "jpeg"), strings.Contains(low, "jpg"):
			cleanName = "attachment.jpg"
		case strings.Contains(low, "ogg"):
			cleanName = "attachment.ogg"
		case strings.Contains(low, "mp4"):
			cleanName = "attachment.mp4"
		case strings.Contains(low, "pdf"):
			cleanName = "attachment.pdf"
		}
	}
	return resolvedMime, cleanName
}

func (m *BridgeManager) executeRichSend(ctx context.Context, req sendMessageRequest) (SendResult, error) {
	if strings.TrimSpace(req.Message) == "" && strings.TrimSpace(req.MediaURL) == "" && strings.TrimSpace(req.MediaPath) == "" && strings.TrimSpace(req.MediaBase64) == "" {
		return SendResult{}, fmt.Errorf("message, media_url, media_path, or media_base64 is required")
	}
	jid, _, err := m.ResolveTarget(ctx, req.Recipient, req.Number, req.Group, req.GroupID)
	if err != nil {
		return SendResult{}, err
	}
	mediaData, mimeType, filename, err := m.loadOutboundMediaWithBase64(req.MediaURL, req.MediaPath, req.MediaBase64, req.Filename)
	if err != nil {
		return SendResult{}, err
	}
	mimeType, filename = applyMimeTypeHint(mimeType, req.MimeType, filename)
	res := m.sendMediaBytes(ctx, jid, req.Message, filename, mimeType, mediaData, SendOptions{
		Mentions:      req.Mentions,
		ReplyToID:     req.ReplyTo,
		ReplyToSender: req.ReplyToSender,
		GifPlayback:   req.GifPlayback,
		ViewOnce:      req.ViewOnce,
		Typing:        req.Typing,
		Expiration:    req.Expiration,
	})
	return res, nil
}

func (m *BridgeManager) handleHASend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !m.checkAPIKey(r, false) {
		writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"ok": false, "details": "Invalid or missing API Key"})
		return
	}
	var req sendMessageRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "Invalid JSON body"})
		return
	}
	if strings.TrimSpace(req.Message) == "" && strings.TrimSpace(req.MediaURL) == "" && strings.TrimSpace(req.MediaPath) == "" && strings.TrimSpace(req.MediaBase64) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "message or media_url is required"})
		return
	}

	jid, _, err := m.ResolveTarget(r.Context(), req.Recipient, req.Number, req.Group, req.GroupID)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": err.Error()})
		return
	}
	mediaBytes, mimeType, filename, err := m.loadOutboundMediaWithBase64(req.MediaURL, req.MediaPath, req.MediaBase64, req.Filename)
	if err != nil {
		code := http.StatusBadGateway
		if strings.Contains(err.Error(), "Invalid media_url") || strings.Contains(err.Error(), "allowed directories") || strings.Contains(err.Error(), "limit") {
			code = http.StatusBadRequest
		}
		writeJSON(w, code, map[string]interface{}{"ok": false, "details": err.Error()})
		return
	}
	mimeType, filename = applyMimeTypeHint(mimeType, req.MimeType, filename)

	res := m.sendMediaBytes(r.Context(), jid, req.Message, filename, mimeType, mediaBytes, SendOptions{
		Mentions:      req.Mentions,
		ReplyToID:     req.ReplyTo,
		ReplyToSender: req.ReplyToSender,
		GifPlayback:   req.GifPlayback,
		ViewOnce:      req.ViewOnce,
		Typing:        req.Typing,
		Expiration:    req.Expiration,
	})
	if !res.OK {
		writeJSON(w, http.StatusBadGateway, map[string]interface{}{"ok": false, "details": res.Details})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok": true,
		"details": map[string]interface{}{
			"message":    res.Details,
			"media_sent": len(mediaBytes) > 0,
			"filename":   filename,
			"bytes":      len(mediaBytes),
			"message_id": res.MessageID,
			"chat_jid":   res.ChatJID,
		},
	})
}

func (m *BridgeManager) handleSend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !m.checkAPIKey(r, false) {
		writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"success": false, "message": "Unauthorized"})
		return
	}
	var req sendMessageRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}
	jid, _, err := m.ResolveTarget(r.Context(), req.Recipient, req.Number, req.Group, req.GroupID)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"success": false, "message": err.Error()})
		return
	}
	mediaBytes, mimeType, filename, err := m.loadOutboundMediaWithBase64(req.MediaURL, req.MediaPath, req.MediaBase64, req.Filename)
	if err != nil {
		code := http.StatusOK
		if strings.Contains(err.Error(), "allowed directories") || strings.Contains(err.Error(), "traversal") || strings.Contains(err.Error(), "denied") {
			code = http.StatusForbidden
		}
		writeJSON(w, code, map[string]interface{}{"success": false, "message": err.Error()})
		return
	}
	res := m.sendMediaBytes(r.Context(), jid, req.Message, filename, mimeType, mediaBytes, SendOptions{
		Mentions:      req.Mentions,
		ReplyToID:     req.ReplyTo,
		ReplyToSender: req.ReplyToSender,
		GifPlayback:   req.GifPlayback,
		ViewOnce:      req.ViewOnce,
		Typing:        req.Typing,
		Expiration:    req.Expiration,
	})
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success":    res.OK,
		"message":    res.Details,
		"message_id": res.MessageID,
		"chat_jid":   res.ChatJID,
	})
}

func (m *BridgeManager) executePoll(ctx context.Context, req pollRequest) (SendResult, error) {
	question := strings.TrimSpace(req.Question)
	if question == "" {
		question = strings.TrimSpace(req.Message)
	}
	if question == "" {
		return SendResult{}, fmt.Errorf("question is required")
	}
	var opts []string
	for _, o := range req.Options {
		if t := strings.TrimSpace(o); t != "" {
			opts = append(opts, t)
		}
	}
	if len(opts) < 2 || len(opts) > 12 {
		return SendResult{}, fmt.Errorf("options must have between 2 and 12 items")
	}

	selectable := req.SelectableCount
	if selectable <= 0 {
		if req.AllowMultipleAnswers {
			selectable = len(opts)
		} else {
			selectable = 1
		}
	}
	if selectable > len(opts) {
		selectable = len(opts)
	}

	jid, _, err := m.ResolveTarget(ctx, req.Recipient, req.Number, req.Group, req.GroupID)
	if err != nil {
		return SendResult{}, err
	}

	m.mu.RLock()
	cli := m.client
	m.mu.RUnlock()
	if cli == nil || !cli.IsConnected() || !cli.IsLoggedIn() {
		return SendResult{OK: false, Details: "Not connected to WhatsApp"}, nil
	}

	msg := cli.BuildPollCreation(question, opts, selectable)
	sctx, scancel := context.WithTimeout(ctx, 30*time.Second)
	resp, err := cli.SendMessage(sctx, jid, msg)
	scancel()
	if err != nil {
		m.recordFailedSend()
		return SendResult{OK: false, Details: err.Error()}, nil
	}

	m.recordSuccessfulSend()
	if m.meta != nil {
		_ = m.meta.SavePoll(string(resp.ID), m.AccountID(), jid.String(), question, opts, req.ActionIDs)
	}
	m.logs.Add("info", fmt.Sprintf("Sent poll id=%s to %s (%d options)", resp.ID, jid.String(), len(opts)))
	return SendResult{
		OK:        true,
		MessageID: string(resp.ID),
		ChatJID:   jid.String(),
		Details:   fmt.Sprintf("Poll sent to %s", jid.String()),
	}, nil
}

func (m *BridgeManager) handlePoll(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !m.checkAPIKey(r, false) {
		writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"ok": false, "details": "Invalid or missing API Key"})
		return
	}
	var req pollRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "Invalid JSON"})
		return
	}
	res, err := m.executePoll(r.Context(), req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": err.Error()})
		return
	}
	if !res.OK {
		writeJSON(w, http.StatusBadGateway, map[string]interface{}{"ok": false, "details": res.Details})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":         true,
		"message_id": res.MessageID,
		"chat_jid":   res.ChatJID,
		"details":    res.Details,
	})
}

func (m *BridgeManager) executeReact(ctx context.Context, req reactRequest) (SendResult, error) {
	if strings.TrimSpace(req.MessageID) == "" {
		return SendResult{}, fmt.Errorf("message_id is required")
	}
	jid, _, err := m.ResolveTarget(ctx, req.Recipient, req.Number, req.Group, req.GroupID)
	if err != nil {
		return SendResult{}, err
	}
	m.mu.RLock()
	cli := m.client
	cc := m.cfg.DefaultCountryCode
	m.mu.RUnlock()
	if cli == nil || !cli.IsConnected() || !cli.IsLoggedIn() {
		return SendResult{OK: false, Details: "Not connected to WhatsApp"}, nil
	}

	senderJID := types.EmptyJID
	if s := strings.TrimSpace(req.Sender); s != "" {
		if strings.Contains(s, "@") {
			senderJID, _ = types.ParseJID(s)
		} else {
			senderJID = types.JID{User: sanitizeRecipient(s, cc), Server: types.DefaultUserServer}
		}
	}

	msg := cli.BuildReaction(jid, senderJID, types.MessageID(strings.TrimSpace(req.MessageID)), req.Emoji)
	sctx, scancel := context.WithTimeout(ctx, 20*time.Second)
	resp, err := cli.SendMessage(sctx, jid, msg)
	scancel()
	if err != nil {
		m.recordFailedSend()
		return SendResult{OK: false, Details: err.Error()}, nil
	}
	m.recordSuccessfulSend()
	return SendResult{OK: true, MessageID: string(resp.ID), ChatJID: jid.String(), Details: "Reaction sent"}, nil
}

func (m *BridgeManager) handleReact(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !m.checkAPIKey(r, false) {
		writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"ok": false, "details": "Invalid or missing API Key"})
		return
	}
	var req reactRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "Invalid JSON"})
		return
	}
	res, err := m.executeReact(r.Context(), req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": err.Error()})
		return
	}
	if !res.OK {
		writeJSON(w, http.StatusBadGateway, map[string]interface{}{"ok": false, "details": res.Details})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (m *BridgeManager) executeEdit(ctx context.Context, req editRequest) (SendResult, error) {
	if strings.TrimSpace(req.MessageID) == "" || strings.TrimSpace(req.Message) == "" {
		return SendResult{}, fmt.Errorf("message_id and message are required")
	}
	jid, _, err := m.ResolveTarget(ctx, req.Recipient, req.Number, req.Group, req.GroupID)
	if err != nil {
		return SendResult{}, err
	}
	m.mu.RLock()
	cli := m.client
	m.mu.RUnlock()
	if cli == nil || !cli.IsConnected() || !cli.IsLoggedIn() {
		return SendResult{OK: false, Details: "Not connected to WhatsApp"}, nil
	}

	edited := &waE2E.Message{Conversation: proto.String(req.Message)}
	msg := cli.BuildEdit(jid, types.MessageID(strings.TrimSpace(req.MessageID)), edited)
	sctx, scancel := context.WithTimeout(ctx, 20*time.Second)
	resp, err := cli.SendMessage(sctx, jid, msg)
	scancel()
	if err != nil {
		m.recordFailedSend()
		return SendResult{OK: false, Details: err.Error()}, nil
	}
	m.recordSuccessfulSend()
	return SendResult{OK: true, MessageID: string(resp.ID), ChatJID: jid.String(), Details: "Message edited"}, nil
}

func (m *BridgeManager) handleEdit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !m.checkAPIKey(r, false) {
		writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"ok": false, "details": "Invalid or missing API Key"})
		return
	}
	var req editRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "Invalid JSON"})
		return
	}
	res, err := m.executeEdit(r.Context(), req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": err.Error()})
		return
	}
	if !res.OK {
		writeJSON(w, http.StatusBadGateway, map[string]interface{}{"ok": false, "details": res.Details})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (m *BridgeManager) executeRevoke(ctx context.Context, req revokeRequest) (SendResult, error) {
	if strings.TrimSpace(req.MessageID) == "" {
		return SendResult{}, fmt.Errorf("message_id is required")
	}
	jid, _, err := m.ResolveTarget(ctx, req.Recipient, req.Number, req.Group, req.GroupID)
	if err != nil {
		return SendResult{}, err
	}
	m.mu.RLock()
	cli := m.client
	cc := m.cfg.DefaultCountryCode
	m.mu.RUnlock()
	if cli == nil || !cli.IsConnected() || !cli.IsLoggedIn() {
		return SendResult{OK: false, Details: "Not connected to WhatsApp"}, nil
	}

	senderJID := types.EmptyJID
	if s := strings.TrimSpace(req.Sender); s != "" {
		if strings.Contains(s, "@") {
			senderJID, _ = types.ParseJID(s)
		} else {
			senderJID = types.JID{User: sanitizeRecipient(s, cc), Server: types.DefaultUserServer}
		}
	}
	sctx, scancel := context.WithTimeout(ctx, 20*time.Second)
	resp, err := cli.RevokeMessage(sctx, jid, types.MessageID(strings.TrimSpace(req.MessageID)))
	if err != nil && senderJID != types.EmptyJID {
		msg := cli.BuildRevoke(jid, senderJID, types.MessageID(strings.TrimSpace(req.MessageID)))
		resp, err = cli.SendMessage(sctx, jid, msg)
	}
	scancel()
	if err != nil {
		m.recordFailedSend()
		return SendResult{OK: false, Details: err.Error()}, nil
	}
	m.recordSuccessfulSend()
	return SendResult{OK: true, MessageID: string(resp.ID), ChatJID: jid.String(), Details: "Message revoked"}, nil
}

func (m *BridgeManager) handleRevoke(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !m.checkAPIKey(r, false) {
		writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"ok": false, "details": "Invalid or missing API Key"})
		return
	}
	var req revokeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "Invalid JSON"})
		return
	}
	res, err := m.executeRevoke(r.Context(), req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": err.Error()})
		return
	}
	if !res.OK {
		writeJSON(w, http.StatusBadGateway, map[string]interface{}{"ok": false, "details": res.Details})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func parseFlexibleTimestamp(raw string) (int64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, fmt.Errorf("empty timestamp")
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		if n > 1e12 {
			n = n / 1000
		}
		return n, nil
	}
	layouts := []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02T15:04"}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t.Unix(), nil
		}
	}
	return 0, fmt.Errorf("invalid timestamp format %q (expected ISO-8601 or unix seconds)", raw)
}

func (m *BridgeManager) handleEventSend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !m.checkAPIKey(r, false) {
		writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"ok": false, "details": "Invalid or missing API Key"})
		return
	}
	var req struct {
		Recipient   string `json:"recipient"`
		Number      string `json:"number"`
		Group       string `json:"group"`
		GroupID     string `json:"group_id"`
		Name        string `json:"name"`
		Description string `json:"description"`
		Location    string `json:"location"`
		JoinLink    string `json:"join_link"`
		StartTime   string `json:"start_time"`
		EndTime     string `json:"end_time"`
		CallType    string `json:"call_type"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "Invalid JSON"})
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || strings.TrimSpace(req.StartTime) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "name and start_time are required"})
		return
	}
	startUnix, err := parseFlexibleTimestamp(req.StartTime)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": err.Error()})
		return
	}
	jid, _, err := m.ResolveTarget(r.Context(), req.Recipient, req.Number, req.Group, req.GroupID)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": err.Error()})
		return
	}

	secret := make([]byte, 32)
	_, _ = rand.Read(secret)

	ev := &waE2E.EventMessage{
		Name:               proto.String(name),
		StartTime:          proto.Int64(startUnix),
		ExtraGuestsAllowed: proto.Bool(true),
	}
	if d := strings.TrimSpace(req.Description); d != "" {
		ev.Description = proto.String(d)
	}
	if loc := strings.TrimSpace(req.Location); loc != "" {
		ev.Location = &waE2E.LocationMessage{Name: proto.String(loc)}
	}
	if jl := strings.TrimSpace(req.JoinLink); jl != "" {
		ev.JoinLink = proto.String(jl)
	}
	if strings.TrimSpace(req.EndTime) != "" {
		if endUnix, err := parseFlexibleTimestamp(req.EndTime); err == nil {
			ev.EndTime = proto.Int64(endUnix)
		}
	}
	switch strings.ToLower(strings.TrimSpace(req.CallType)) {
	case "video", "voice":
		ev.IsScheduleCall = proto.Bool(true)
	}

	m.mu.RLock()
	cli := m.client
	m.mu.RUnlock()
	if cli == nil || !cli.IsConnected() || !cli.IsLoggedIn() {
		writeJSON(w, http.StatusBadGateway, map[string]interface{}{"ok": false, "details": "Not connected to WhatsApp"})
		return
	}

	msg := &waE2E.Message{
		MessageContextInfo: &waE2E.MessageContextInfo{MessageSecret: secret},
		EventMessage:       ev,
	}
	sctx, scancel := context.WithTimeout(r.Context(), 30*time.Second)
	resp, err := cli.SendMessage(sctx, jid, msg)
	scancel()
	if err != nil {
		m.recordFailedSend()
		writeJSON(w, http.StatusBadGateway, map[string]interface{}{"ok": false, "details": err.Error()})
		return
	}
	m.recordSuccessfulSend()
	writeJSON(w, http.StatusOK, SendResult{OK: true, MessageID: string(resp.ID), ChatJID: jid.String(), Details: "Event sent"})
}

func (m *BridgeManager) handleLocation(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !m.checkAPIKey(r, false) {
		writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"ok": false, "details": "Invalid or missing API Key"})
		return
	}
	var req struct {
		Recipient string   `json:"recipient"`
		Number    string   `json:"number"`
		Group     string   `json:"group"`
		GroupID   string   `json:"group_id"`
		Latitude  *float64 `json:"latitude"`
		Longitude *float64 `json:"longitude"`
		Name      string   `json:"name"`
		Address   string   `json:"address"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "Invalid JSON"})
		return
	}
	if req.Latitude == nil || req.Longitude == nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "latitude and longitude are required"})
		return
	}
	jid, _, err := m.ResolveTarget(r.Context(), req.Recipient, req.Number, req.Group, req.GroupID)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": err.Error()})
		return
	}

	m.mu.RLock()
	cli := m.client
	m.mu.RUnlock()
	if cli == nil || !cli.IsConnected() || !cli.IsLoggedIn() {
		writeJSON(w, http.StatusBadGateway, map[string]interface{}{"ok": false, "details": "Not connected to WhatsApp"})
		return
	}

	locMsg := &waE2E.LocationMessage{
		DegreesLatitude:  req.Latitude,
		DegreesLongitude: req.Longitude,
	}
	if strings.TrimSpace(req.Name) != "" {
		locMsg.Name = proto.String(strings.TrimSpace(req.Name))
	}
	if strings.TrimSpace(req.Address) != "" {
		locMsg.Address = proto.String(strings.TrimSpace(req.Address))
	}

	sctx, scancel := context.WithTimeout(r.Context(), 20*time.Second)
	resp, err := cli.SendMessage(sctx, jid, &waE2E.Message{LocationMessage: locMsg})
	scancel()
	if err != nil {
		m.recordFailedSend()
		writeJSON(w, http.StatusBadGateway, map[string]interface{}{"ok": false, "details": err.Error()})
		return
	}
	m.recordSuccessfulSend()
	writeJSON(w, http.StatusOK, SendResult{OK: true, MessageID: string(resp.ID), ChatJID: jid.String(), Details: "Location sent"})
}

func (m *BridgeManager) handleContact(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !m.checkAPIKey(r, false) {
		writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"ok": false, "details": "Invalid or missing API Key"})
		return
	}
	var req struct {
		Recipient   string `json:"recipient"`
		Number      string `json:"number"`
		Group       string `json:"group"`
		GroupID     string `json:"group_id"`
		DisplayName string `json:"display_name"`
		Phone       string `json:"phone"`
		Vcard       string `json:"vcard"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "Invalid JSON"})
		return
	}
	name := strings.TrimSpace(req.DisplayName)
	if name == "" || (strings.TrimSpace(req.Phone) == "" && strings.TrimSpace(req.Vcard) == "") {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "display_name and (phone or vcard) are required"})
		return
	}
	jid, _, err := m.ResolveTarget(r.Context(), req.Recipient, req.Number, req.Group, req.GroupID)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": err.Error()})
		return
	}

	m.mu.RLock()
	cli := m.client
	cc := m.cfg.DefaultCountryCode
	m.mu.RUnlock()
	if cli == nil || !cli.IsConnected() || !cli.IsLoggedIn() {
		writeJSON(w, http.StatusBadGateway, map[string]interface{}{"ok": false, "details": "Not connected to WhatsApp"})
		return
	}

	vcard := strings.TrimSpace(req.Vcard)
	if vcard == "" {
		digits := sanitizeRecipient(req.Phone, cc)
		vcard = fmt.Sprintf("BEGIN:VCARD\nVERSION:3.0\nFN:%s\nTEL;type=CELL;type=VOICE;waid=%s:+%s\nEND:VCARD", name, digits, digits)
	}

	sctx, scancel := context.WithTimeout(r.Context(), 20*time.Second)
	resp, err := cli.SendMessage(sctx, jid, &waE2E.Message{
		ContactMessage: &waE2E.ContactMessage{
			DisplayName: proto.String(name),
			Vcard:       proto.String(vcard),
		},
	})
	scancel()
	if err != nil {
		m.recordFailedSend()
		writeJSON(w, http.StatusBadGateway, map[string]interface{}{"ok": false, "details": err.Error()})
		return
	}
	m.recordSuccessfulSend()
	writeJSON(w, http.StatusOK, SendResult{OK: true, MessageID: string(resp.ID), ChatJID: jid.String(), Details: "Contact sent"})
}

func (m *BridgeManager) handleMarkRead(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !m.checkAPIKey(r, false) {
		writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"ok": false, "details": "Invalid or missing API Key"})
		return
	}
	var req struct {
		Recipient  string   `json:"recipient"`
		Number     string   `json:"number"`
		Group      string   `json:"group"`
		GroupID    string   `json:"group_id"`
		MessageIDs []string `json:"message_ids"`
		Sender     string   `json:"sender"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "Invalid JSON"})
		return
	}
	if len(req.MessageIDs) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "message_ids is required"})
		return
	}
	jid, _, err := m.ResolveTarget(r.Context(), req.Recipient, req.Number, req.Group, req.GroupID)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": err.Error()})
		return
	}

	m.mu.RLock()
	cli := m.client
	cc := m.cfg.DefaultCountryCode
	m.mu.RUnlock()
	if cli == nil || !cli.IsConnected() || !cli.IsLoggedIn() {
		writeJSON(w, http.StatusBadGateway, map[string]interface{}{"ok": false, "details": "Not connected to WhatsApp"})
		return
	}

	ids := make([]types.MessageID, 0, len(req.MessageIDs))
	for _, id := range req.MessageIDs {
		if t := strings.TrimSpace(id); t != "" {
			ids = append(ids, types.MessageID(t))
		}
	}
	senderJID := types.EmptyJID
	if s := strings.TrimSpace(req.Sender); s != "" {
		if strings.Contains(s, "@") {
			senderJID, _ = types.ParseJID(s)
		} else {
			senderJID = types.JID{User: sanitizeRecipient(s, cc), Server: types.DefaultUserServer}
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if err := cli.MarkRead(ctx, ids, time.Now(), jid, senderJID); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]interface{}{"ok": false, "details": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "chat_jid": jid.String(), "marked": len(ids)})
}

func (m *BridgeManager) handlePresence(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !m.checkAPIKey(r, false) {
		writeJSON(w, http.StatusUnauthorized, map[string]interface{}{"ok": false, "details": "Invalid or missing API Key"})
		return
	}
	var req struct {
		Recipient string `json:"recipient"`
		Number    string `json:"number"`
		Group     string `json:"group"`
		GroupID   string `json:"group_id"`
		State     string `json:"state"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "Invalid JSON"})
		return
	}
	state := strings.ToLower(strings.TrimSpace(req.State))
	switch state {
	case "composing", "recording", "paused", "available", "unavailable":
	default:
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": "invalid presence state (expected composing, recording, paused, available, or unavailable)"})
		return
	}

	m.mu.RLock()
	cli := m.client
	m.mu.RUnlock()
	if cli == nil || !cli.IsConnected() || !cli.IsLoggedIn() {
		writeJSON(w, http.StatusBadGateway, map[string]interface{}{"ok": false, "details": "Not connected to WhatsApp"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	if state == "available" || state == "unavailable" {
		p := types.PresenceAvailable
		if state == "unavailable" {
			p = types.PresenceUnavailable
		}
		if err := cli.SendPresence(ctx, p); err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]interface{}{"ok": false, "details": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "state": state})
		return
	}

	jid, _, err := m.ResolveTarget(ctx, req.Recipient, req.Number, req.Group, req.GroupID)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "details": err.Error()})
		return
	}
	if jid.Server == types.NewsletterServer {
		writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "chat_jid": jid.String(), "state": state, "ignored": true})
		return
	}

	chatPres := types.ChatPresenceComposing
	mediaType := types.ChatPresenceMediaText
	if state == "recording" {
		mediaType = types.ChatPresenceMediaAudio
	} else if state == "paused" {
		chatPres = types.ChatPresencePaused
	}
	if err := cli.SendChatPresence(ctx, jid, chatPres, mediaType); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]interface{}{"ok": false, "details": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "chat_jid": jid.String(), "state": state})
}

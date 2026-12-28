package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	waE2E "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

type IncomingFilterMeta struct {
	Mode              string
	AllowedGroups     []string
	AllowedNumbers    []string
	DetectOwnMessages bool
	DefaultCC         string
	IsFromMe          bool
	IsGroup           bool
	IsChannel         bool
	IsBroadcast       bool
	SenderPhone       string
	ChatName          string
	GroupID           string
}

func shouldProcessIncoming(meta IncomingFilterMeta) bool {
	if meta.IsBroadcast {
		return false
	}
	mode, ok := normalizeIncomingMode(meta.Mode)
	if !ok || mode == "disabled" {
		return false
	}

	if meta.IsFromMe {
		if !(meta.DetectOwnMessages && (meta.IsGroup || meta.IsChannel)) {
			return false
		}
	}

	isGroupOrChannel := meta.IsGroup || meta.IsChannel

	switch mode {
	case "groups_only":
		if !isGroupOrChannel {
			return false
		}
	case "numbers_only":
		if isGroupOrChannel || len(meta.AllowedNumbers) == 0 {
			return false
		}
		if !matchesAllowedNumber(meta.SenderPhone, meta.AllowedNumbers, meta.DefaultCC) {
			return false
		}
		return true
	}

	// "all" (and allowed_groups check for groups_only)
	if isGroupOrChannel && len(meta.AllowedGroups) > 0 {
		if !matchesAllowedGroup(meta.ChatName, meta.GroupID, meta.AllowedGroups) {
			return false
		}
	}
	if !isGroupOrChannel && len(meta.AllowedNumbers) > 0 {
		if !matchesAllowedNumber(meta.SenderPhone, meta.AllowedNumbers, meta.DefaultCC) {
			return false
		}
	}
	return true
}

func matchesAllowedGroup(chatName, groupID string, allowed []string) bool {
	nameLower := strings.ToLower(strings.TrimSpace(chatName))
	idClean := strings.Split(strings.TrimSpace(groupID), "@")[0]
	for _, entry := range allowed {
		e := strings.TrimSpace(entry)
		if e == "" {
			continue
		}
		if strings.Split(e, "@")[0] == idClean && idClean != "" {
			return true
		}
		if nameLower != "" && strings.ToLower(e) == nameLower {
			return true
		}
	}
	return false
}

func matchesAllowedNumber(senderPhone string, allowed []string, defaultCC string) bool {
	sDigits := nonDigitRe.ReplaceAllString(strings.Split(senderPhone, "@")[0], "")
	if sDigits == "" {
		return false
	}
	for _, entry := range allowed {
		e := strings.TrimSpace(entry)
		if e == "" {
			continue
		}
		aDigits := sanitizeRecipient(e, defaultCC)
		aRaw := nonDigitRe.ReplaceAllString(strings.Split(e, "@")[0], "")
		if sDigits == aDigits || sDigits == aRaw {
			return true
		}
	}
	return false
}

func resolveSenderPhone(ctx context.Context, cli *whatsmeow.Client, info types.MessageInfo) string {
	sender := info.Sender
	if (sender.Server == types.HiddenUserServer || sender.Server == types.HostedLIDServer) && cli != nil {
		if info.SenderAlt.Server == types.DefaultUserServer && info.SenderAlt.User != "" {
			return info.SenderAlt.User
		}
		if cli.Store != nil && cli.Store.LIDs != nil {
			if pn, err := cli.Store.LIDs.GetPNForLID(ctx, sender); err == nil && pn.User != "" {
				return pn.User
			}
		}
	}
	if sender.Server == types.DefaultUserServer || sender.Server == types.HostedServer {
		return sender.User
	}
	if info.SenderAlt.User != "" {
		return info.SenderAlt.User
	}
	return sender.User
}

func (m *BridgeManager) resolveChatName(ctx context.Context, chatJID types.JID) string {
	m.mu.RLock()
	cli := m.client
	cached := m.groupsCache
	m.mu.RUnlock()

	if chatJID.Server != types.GroupServer && chatJID.Server != types.NewsletterServer {
		return resolveContactDisplayName(ctx, cli, chatJID)
	}
	for _, g := range cached {
		if g.JID == chatJID.String() || g.ID == chatJID.User {
			return g.Name
		}
	}
	list, err := m.ListGroups(ctx, false)
	if err == nil {
		for _, g := range list {
			if g.JID == chatJID.String() || g.ID == chatJID.User {
				return g.Name
			}
		}
	}
	return ""
}

func unwrapMessage(msg *waE2E.Message) *waE2E.Message {
	cur := msg
	for i := 0; i < 4 && cur != nil; i++ {
		switch {
		case cur.GetEphemeralMessage() != nil && cur.GetEphemeralMessage().GetMessage() != nil:
			cur = cur.GetEphemeralMessage().GetMessage()
		case cur.GetViewOnceMessage() != nil && cur.GetViewOnceMessage().GetMessage() != nil:
			cur = cur.GetViewOnceMessage().GetMessage()
		case cur.GetViewOnceMessageV2() != nil && cur.GetViewOnceMessageV2().GetMessage() != nil:
			cur = cur.GetViewOnceMessageV2().GetMessage()
		case cur.GetViewOnceMessageV2Extension() != nil && cur.GetViewOnceMessageV2Extension().GetMessage() != nil:
			cur = cur.GetViewOnceMessageV2Extension().GetMessage()
		case cur.GetDocumentWithCaptionMessage() != nil && cur.GetDocumentWithCaptionMessage().GetMessage() != nil:
			cur = cur.GetDocumentWithCaptionMessage().GetMessage()
		case cur.GetEditedMessage() != nil && cur.GetEditedMessage().GetMessage() != nil:
			cur = cur.GetEditedMessage().GetMessage()
		default:
			return cur
		}
	}
	return cur
}

func extractMessageBody(msg *waE2E.Message) string {
	msg = unwrapMessage(msg)
	if msg == nil {
		return ""
	}
	if txt := msg.GetConversation(); txt != "" {
		return txt
	}
	if ext := msg.GetExtendedTextMessage(); ext != nil && ext.GetText() != "" {
		return ext.GetText()
	}
	if img := msg.GetImageMessage(); img != nil && img.GetCaption() != "" {
		return img.GetCaption()
	}
	if vid := msg.GetVideoMessage(); vid != nil && vid.GetCaption() != "" {
		return vid.GetCaption()
	}
	if doc := msg.GetDocumentMessage(); doc != nil && doc.GetCaption() != "" {
		return doc.GetCaption()
	}
	return ""
}

var safeIDRe = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)

func (m *BridgeManager) downloadIncomingMedia(ctx context.Context, cli *whatsmeow.Client, msgID string, msg *waE2E.Message, cfg AppConfig) (string, string, string, bool) {
	if msg == nil || cli == nil {
		return "", "", "", false
	}

	var dlMsg whatsmeow.DownloadableMessage
	var mimeType, origFilename, defaultExt string
	var fileLen uint64

	switch {
	case msg.GetImageMessage() != nil:
		im := msg.GetImageMessage()
		dlMsg = im
		mimeType = im.GetMimetype()
		fileLen = im.GetFileLength()
		defaultExt = ".jpg"
	case msg.GetVideoMessage() != nil:
		vm := msg.GetVideoMessage()
		dlMsg = vm
		mimeType = vm.GetMimetype()
		fileLen = vm.GetFileLength()
		defaultExt = ".mp4"
	case msg.GetAudioMessage() != nil:
		am := msg.GetAudioMessage()
		dlMsg = am
		mimeType = am.GetMimetype()
		fileLen = am.GetFileLength()
		defaultExt = ".ogg"
	case msg.GetDocumentMessage() != nil:
		dm := msg.GetDocumentMessage()
		dlMsg = dm
		mimeType = dm.GetMimetype()
		origFilename = dm.GetFileName()
		fileLen = dm.GetFileLength()
		defaultExt = ".bin"
	case msg.GetStickerMessage() != nil:
		sm := msg.GetStickerMessage()
		dlMsg = sm
		mimeType = sm.GetMimetype()
		fileLen = sm.GetFileLength()
		defaultExt = ".webp"
	default:
		return "", "", "", false
	}

	dlDir := effectiveMediaDir(cfg, m.storeDir)
	if dlDir == "" || hasPathPrefix(strings.TrimSpace(cfg.MediaDownloadPath), "/config/www") {
		return "", "", mimeType, true
	}

	maxBytes := uint64(cfg.MediaMaxMB) * 1024 * 1024
	if maxBytes > 0 && fileLen > maxBytes {
		m.logs.Add("warn", fmt.Sprintf("Skipped inbound media %s: size %d exceeds %dMB limit", msgID, fileLen, cfg.MediaMaxMB))
		return "", "", mimeType, true
	}

	dctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	data, err := cli.Download(dctx, dlMsg)
	cancel()
	if err != nil {
		m.logs.Add("warn", fmt.Sprintf("Failed downloading inbound media %s: %v", msgID, err))
		return "", "", mimeType, true
	}
	if maxBytes > 0 && uint64(len(data)) > maxBytes {
		return "", "", mimeType, true
	}

	outPath, outName, saveErr := saveMediaToCache(dlDir, msgID, origFilename, mimeType, defaultExt, data)
	if saveErr != nil {
		m.logs.Add("warn", fmt.Sprintf("Failed saving media file: %v", saveErr))
		return "", "", mimeType, true
	}
	return outPath, outName, mimeType, true
}

func (m *BridgeManager) emitInboundEvent(eventType string, payload map[string]interface{}) {
	accID := m.AccountID()
	if m.hub != nil {
		m.hub.Broadcast(eventType, accID, payload)
	}
	if m.meta != nil {
		_ = m.meta.RecordEvent(accID, eventType, payload)
	}

	m.mu.RLock()
	whURL := strings.TrimSpace(m.cfg.WebhookURL)
	whSecret := m.cfg.WebhookSecret
	m.mu.RUnlock()

	if whURL != "" {
		go m.postWebhook(whURL, whSecret, eventType, payload)
	}
}

func (m *BridgeManager) postWebhook(targetURL, secret, eventType string, payload map[string]interface{}) {
	envelope := map[string]interface{}{
		"v":          1,
		"type":       eventType,
		"account_id": m.AccountID(),
		"ts":         time.Now().UTC().Format(time.RFC3339),
		"data":       payload,
	}
	raw, err := json.Marshal(envelope)
	if err != nil {
		return
	}
	req, err := http.NewRequest(http.MethodPost, targetURL, bytes.NewReader(raw))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	if strings.TrimSpace(secret) != "" {
		mac := hmac.New(sha256.New, []byte(secret))
		_, _ = mac.Write(raw)
		req.Header.Set("X-WA-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	}
	hc := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{Proxy: nil}}
	resp, err := hc.Do(req)
	if err != nil {
		m.logs.Add("warn", fmt.Sprintf("Webhook %s failed: %v", eventType, err))
		return
	}
	_ = resp.Body.Close()
}

func (m *BridgeManager) handleIncomingMessage(cli *whatsmeow.Client, evt *events.Message) {
	if evt == nil || evt.Message == nil {
		return
	}
	if evt.Info.Chat == types.StatusBroadcastJID || evt.Info.Chat.Server == types.BroadcastServer {
		return
	}

	m.mu.RLock()
	cfg := m.cfg
	m.mu.RUnlock()

	mode, _ := normalizeIncomingMode(cfg.IncomingMessagesMode)
	if mode == "disabled" {
		return
	}

	ctx := context.Background()
	senderPhone := resolveSenderPhone(ctx, cli, evt.Info)
	isChannel := evt.Info.Chat.Server == types.NewsletterServer
	isGroup := evt.Info.IsGroup || evt.Info.Chat.Server == types.GroupServer
	groupID := ""
	if isGroup || isChannel {
		groupID = evt.Info.Chat.User
	}

	// Handle decrypted poll votes
	if pollUpd := evt.Message.GetPollUpdateMessage(); pollUpd != nil {
		pollVote, err := cli.DecryptPollVote(ctx, evt)
		if err != nil {
			m.logs.Add("warn", fmt.Sprintf("Failed decrypting poll vote from %s: %v", senderPhone, err))
			return
		}
		pollID := pollUpd.GetPollCreationMessageKey().GetID()
		var selectedNames, selectedActions []string
		var question string
		if m.meta != nil && pollID != "" {
			if sp, perr := m.meta.GetPoll(pollID); perr == nil {
				question = sp.Question
				selectedNames, selectedActions = ResolvePollHashes(sp, pollVote.GetSelectedOptions())
			}
		}
		payload := map[string]interface{}{
			"poll_id":             pollID,
			"question":            question,
			"voter":               senderPhone,
			"voter_name":          evt.Info.PushName,
			"chat_jid":            evt.Info.Chat.String(),
			"is_group":            isGroup,
			"group_id":            groupID,
			"selected_options":    selectedNames,
			"selected_action_ids": selectedActions,
			"timestamp":           evt.Info.Timestamp.Unix(),
		}
		if cfg.IncomingLogLevel == "FULL" || cfg.IncomingLogLevel == "COMPACT" {
			m.logs.Add("info", fmt.Sprintf("[POLL_VOTE] voter=%s poll=%s options=%v", senderPhone, pollID, selectedNames))
		}
		m.emitInboundEvent("poll_vote_received", payload)
		return
	}

	// Handle emoji reactions
	if react := evt.Message.GetReactionMessage(); react != nil {
		chatName := m.resolveChatName(ctx, evt.Info.Chat)
		if !shouldProcessIncoming(IncomingFilterMeta{
			Mode:              cfg.IncomingMessagesMode,
			AllowedGroups:     cfg.AllowedGroups,
			AllowedNumbers:    cfg.AllowedNumbers,
			DetectOwnMessages: cfg.DetectOwnMessages,
			DefaultCC:         cfg.DefaultCountryCode,
			IsFromMe:          evt.Info.IsFromMe,
			IsGroup:           isGroup,
			IsChannel:         isChannel,
			SenderPhone:       senderPhone,
			ChatName:          chatName,
			GroupID:           groupID,
		}) {
			return
		}
		payload := map[string]interface{}{
			"target_message_id": react.GetKey().GetID(),
			"emoji":             react.GetText(),
			"sender":            senderPhone,
			"sender_name":       evt.Info.PushName,
			"chat_jid":          evt.Info.Chat.String(),
			"is_group":          isGroup,
			"group_id":          groupID,
			"chat_name":         chatName,
			"timestamp":         evt.Info.Timestamp.Unix(),
		}
		if cfg.IncomingLogLevel != "NONE" {
			m.logs.Add("info", fmt.Sprintf("[REACTION] sender=%s emoji=%q target=%s", senderPhone, react.GetText(), react.GetKey().GetID()))
		}
		if m.meta != nil {
			_ = m.meta.RecordReaction(m.AccountID(), evt.Info.Chat.String(), react.GetKey().GetID(), senderPhone, react.GetText())
		}
		m.emitInboundEvent("reaction_received", payload)
		return
	}

	pnHint := ""
	if evt.Info.Chat.User == evt.Info.Sender.User && evt.Info.SenderAlt.Server == types.DefaultUserServer {
		pnHint = evt.Info.SenderAlt.String()
	}
	canonicalChat := normalizeChatJID(ctx, cli, evt.Info.Chat.String(), pnHint)
	if canonicalChat.IsEmpty() {
		canonicalChat = evt.Info.Chat.ToNonAD()
	}
	chatJIDStr := canonicalChat.String()

	innerMsg := unwrapMessage(evt.Message)
	if innerMsg == nil {
		return
	}

	// Skip pure protocol / encryption control frames (key rotation, revokes, ephemeral settings, etc.)
	if innerMsg.GetProtocolMessage() != nil || innerMsg.GetSenderKeyDistributionMessage() != nil {
		if extractMessageBody(innerMsg) == "" &&
			innerMsg.GetImageMessage() == nil &&
			innerMsg.GetVideoMessage() == nil &&
			innerMsg.GetAudioMessage() == nil &&
			innerMsg.GetDocumentMessage() == nil &&
			innerMsg.GetStickerMessage() == nil &&
			innerMsg.GetLocationMessage() == nil &&
			innerMsg.GetContactMessage() == nil {
			return
		}
	}

	chatName := m.resolveChatName(ctx, canonicalChat)
	body := extractMessageBody(innerMsg)
	allowedForAutomation := shouldProcessIncoming(IncomingFilterMeta{
		Mode:              cfg.IncomingMessagesMode,
		AllowedGroups:     cfg.AllowedGroups,
		AllowedNumbers:    cfg.AllowedNumbers,
		DetectOwnMessages: cfg.DetectOwnMessages,
		DefaultCC:         cfg.DefaultCountryCode,
		IsFromMe:          evt.Info.IsFromMe,
		IsGroup:           isGroup,
		IsChannel:         isChannel,
		SenderPhone:       senderPhone,
		ChatName:          chatName,
		GroupID:           groupID,
	})
	if !allowedForAutomation && !evt.Info.IsFromMe {
		return
	}

	mediaPath, mediaFilename, mediaMime, hasMedia := "", "", "", false
	if allowedForAutomation || evt.Info.IsFromMe {
		mediaPath, mediaFilename, mediaMime, hasMedia = m.downloadIncomingMedia(ctx, cli, string(evt.Info.ID), innerMsg, cfg)
	}

	msgType := "text"
	if hasMedia {
		msgType = "media"
		lowMime := strings.ToLower(mediaMime)
		switch {
		case strings.HasPrefix(lowMime, "image/"):
			msgType = "image"
		case strings.HasPrefix(lowMime, "video/"):
			msgType = "video"
		case strings.HasPrefix(lowMime, "audio/"):
			msgType = "audio"
		default:
			msgType = "document"
		}
	} else if innerMsg.GetLocationMessage() != nil {
		msgType = "location"
	} else if innerMsg.GetContactMessage() != nil {
		msgType = "contact"
	}

	// Ignore empty non-content system/sync frames so they never store "[text]" or inflate unread_count
	if strings.TrimSpace(body) == "" && !hasMedia && msgType == "text" {
		return
	}

	replyToID := ""
	if ext := innerMsg.GetExtendedTextMessage(); ext != nil && ext.GetContextInfo() != nil {
		replyToID = ext.GetContextInfo().GetStanzaID()
	}

	if m.meta != nil {
		_ = m.meta.UpsertChatMessage(StoredChatMessage{
			AccountID:     m.AccountID(),
			MessageID:     string(evt.Info.ID),
			ChatJID:       chatJIDStr,
			Sender:        senderPhone,
			SenderName:    evt.Info.PushName,
			Body:          body,
			MsgType:       msgType,
			FromMe:        evt.Info.IsFromMe,
			Timestamp:     evt.Info.Timestamp.Unix(),
			HasMedia:      hasMedia,
			MediaPath:     mediaPath,
			MediaFilename: mediaFilename,
			MediaMimetype: mediaMime,
			MediaMetaJSON: extractMediaDownloadMeta(innerMsg),
			ReplyToID:     replyToID,
			ChatName:      chatName,
			IsGroup:       isGroup,
			IsChannel:     isChannel,
		})
	}

	if !allowedForAutomation {
		// Mirror messages sent from the linked phone into the live dashboard without firing automations
		if evt.Info.IsFromMe && m.hub != nil {
			mirrorPayload := map[string]interface{}{
				"message_id":  string(evt.Info.ID),
				"chat_jid":    chatJIDStr,
				"from":        chatJIDStr,
				"body":        body,
				"type":        msgType,
				"sender":      senderPhone,
				"sender_name": evt.Info.PushName,
				"is_group":    isGroup,
				"is_channel":  isChannel,
				"chat_name":   chatName,
				"from_me":     true,
				"timestamp":   evt.Info.Timestamp.Unix(),
				"has_media":   hasMedia,
			}
			if mediaFilename != "" {
				mirrorPayload["media_filename"] = mediaFilename
				mirrorPayload["media_mimetype"] = mediaMime
			}
			if mediaPath != "" {
				mirrorPayload["media_id"] = string(evt.Info.ID)
			}
			m.hub.Broadcast("message_sent", m.AccountID(), mirrorPayload)
		}
		return
	}

	var author interface{} = nil
	if isGroup {
		author = evt.Info.Sender.String()
	}

	payload := map[string]interface{}{
		"message_id":  string(evt.Info.ID),
		"chat_jid":    chatJIDStr,
		"from":        chatJIDStr,
		"to":          cli.Store.GetJID().String(),
		"body":        body,
		"type":        msgType,
		"sender":      senderPhone,
		"sender_name": evt.Info.PushName,
		"author":      author,
		"is_group":    isGroup,
		"is_channel":  isChannel,
		"chat_name":   chatName,
		"group_id":    groupID,
		"from_me":     evt.Info.IsFromMe,
		"timestamp":   evt.Info.Timestamp.Unix(),
		"has_media":   hasMedia,
	}
	if replyToID != "" {
		payload["reply_to"] = replyToID
	}
	if mediaFilename != "" {
		payload["media_filename"] = mediaFilename
		payload["media_mimetype"] = mediaMime
	}
	if mediaPath != "" {
		payload["media_path"] = mediaPath
		payload["media_id"] = string(evt.Info.ID)
	}

	m.mu.Lock()
	m.messagesReceived++
	m.mu.Unlock()

	switch cfg.IncomingLogLevel {
	case "COMPACT":
		m.logs.Add("info", fmt.Sprintf("[IN] sender=%s chat=%s type=%s media=%v", senderPhone, chatJIDStr, msgType, hasMedia))
	case "FULL":
		rawB, _ := json.Marshal(payload)
		m.logs.Add("info", fmt.Sprintf("[IN] %s", string(rawB)))
	}

	m.emitInboundEvent("message_received", payload)
}

func (m *BridgeManager) handleGroupInfoEvent(cli *whatsmeow.Client, evt *events.GroupInfo) {
	if evt == nil || evt.JID.IsEmpty() {
		return
	}
	if len(evt.Join) == 0 && len(evt.Leave) == 0 {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()

	groupJID := evt.JID.ToNonAD().String()
	groupID := evt.JID.User
	groupName := ""

	m.mu.RLock()
	for _, g := range m.groupsCache {
		if g.JID == groupJID && strings.TrimSpace(g.Name) != "" {
			groupName = strings.TrimSpace(g.Name)
			break
		}
	}
	m.mu.RUnlock()

	if groupName == "" && cli != nil && cli.IsConnected() {
		if info, err := cli.GetGroupInfo(ctx, evt.JID); err == nil && info != nil {
			groupName = strings.TrimSpace(info.Name)
		}
	}

	resolveMembers := func(jids []types.JID) (members []string, phones []string, names []string, mentions []string) {
		seen := make(map[string]bool, len(jids))
		for _, raw := range jids {
			if raw.IsEmpty() {
				continue
			}
			norm := raw.ToNonAD()
			if cli != nil {
				if mapped := normalizeChatJID(ctx, cli, raw.String(), ""); !mapped.IsEmpty() {
					norm = mapped.ToNonAD()
				}
			}
			jStr := norm.String()
			if seen[jStr] {
				continue
			}
			seen[jStr] = true
			members = append(members, jStr)

			phone := ""
			if norm.Server == types.DefaultUserServer && norm.User != "" {
				phone = norm.User
			}
			if phone != "" {
				phones = append(phones, phone)
				mentions = append(mentions, phone)
			} else {
				mentions = append(mentions, jStr)
			}

			disp := ""
			if cli != nil && cli.Store != nil && cli.Store.Contacts != nil {
				if ci, err := cli.Store.Contacts.GetContact(ctx, norm); err == nil && ci.Found {
					disp = firstNonEmpty(ci.FullName, ci.FirstName, ci.BusinessName, ci.PushName)
				}
			}
			if disp == "" {
				if phone != "" {
					disp = phone
				} else {
					disp = norm.User
				}
			}
			names = append(names, disp)
		}
		return
	}

	actor := ""
	if evt.Sender != nil && !evt.Sender.IsEmpty() {
		actor = evt.Sender.ToNonAD().String()
	}
	ts := evt.Timestamp.Unix()
	if ts <= 0 {
		ts = time.Now().Unix()
	}

	if len(evt.Join) > 0 {
		members, phones, names, mentions := resolveMembers(evt.Join)
		if len(members) > 0 {
			payload := map[string]interface{}{
				"action":            "join",
				"chat_jid":          groupJID,
				"group_jid":         groupJID,
				"group_id":          groupID,
				"group_name":        groupName,
				"participants":      members,
				"phones":            phones,
				"participant_names": names,
				"mentions":          mentions,
				"reason":            strings.TrimSpace(evt.JoinReason),
				"actor":             actor,
				"timestamp":         ts,
			}
			m.logs.Add("info", fmt.Sprintf("[GROUP_JOIN] group=%s (%s) joined=%v", groupName, groupJID, names))
			m.emitInboundEvent("group_join", payload)
		}
	}

	if len(evt.Leave) > 0 {
		members, phones, names, mentions := resolveMembers(evt.Leave)
		if len(members) > 0 {
			payload := map[string]interface{}{
				"action":            "leave",
				"chat_jid":          groupJID,
				"group_jid":         groupJID,
				"group_id":          groupID,
				"group_name":        groupName,
				"participants":      members,
				"phones":            phones,
				"participant_names": names,
				"mentions":          mentions,
				"reason":            "",
				"actor":             actor,
				"timestamp":         ts,
			}
			m.logs.Add("info", fmt.Sprintf("[GROUP_LEAVE] group=%s (%s) left=%v", groupName, groupJID, names))
			m.emitInboundEvent("group_leave", payload)
		}
	}
}

func (m *BridgeManager) startRetentionLoop(stopCh <-chan struct{}) {
	runOnce := func() {
		m.mu.RLock()
		cfgCopy := m.cfg
		stDir := m.storeDir
		days := cfgCopy.MediaRetentionDays
		m.mu.RUnlock()

		if dlDir := effectiveMediaDir(cfgCopy, stDir); dlDir != "" && days > 0 {
			_ = pruneExpiredMedia(dlDir, days)
		}
		if m.meta != nil {
			_ = m.meta.CleanupOldPolls(90)
		}
	}

	runOnce()
	ticker := time.NewTicker(6 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-stopCh:
			return
		case <-ticker.C:
			runOnce()
		}
	}
}

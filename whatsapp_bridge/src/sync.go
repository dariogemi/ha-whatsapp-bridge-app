package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/appstate"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

func normalizeChatJID(ctx context.Context, cli *whatsmeow.Client, rawJID string, pnHint string) types.JID {
	raw := strings.TrimSpace(rawJID)
	if raw == "" {
		return types.EmptyJID
	}
	jid, err := types.ParseJID(raw)
	if err != nil {
		return types.EmptyJID
	}
	if jid == types.StatusBroadcastJID || jid.Server == types.BroadcastServer {
		return types.EmptyJID
	}

	if jid.Server == types.HiddenUserServer || jid.Server == types.HostedLIDServer {
		if hint := strings.TrimSpace(pnHint); hint != "" {
			if parsed, perr := types.ParseJID(hint); perr == nil && parsed.Server == types.DefaultUserServer && parsed.User != "" {
				return parsed.ToNonAD()
			}
		}
		if cli != nil && cli.Store != nil && cli.Store.LIDs != nil {
			if pn, lerr := cli.Store.LIDs.GetPNForLID(ctx, jid); lerr == nil && pn.User != "" {
				return pn.ToNonAD()
			}
		}
	}
	return jid.ToNonAD()
}

func resolveContactDisplayName(ctx context.Context, cli *whatsmeow.Client, jid types.JID) string {
	if cli == nil || cli.Store == nil || cli.Store.Contacts == nil || jid.IsEmpty() {
		return ""
	}
	info, err := cli.Store.Contacts.GetContact(ctx, jid.ToNonAD())
	if err != nil || !info.Found {
		return ""
	}
	for _, candidate := range []string{info.FullName, info.FirstName, info.BusinessName, info.PushName} {
		if clean := strings.TrimSpace(candidate); clean != "" {
			return clean
		}
	}
	return ""
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if clean := strings.TrimSpace(v); clean != "" {
			return clean
		}
	}
	return ""
}

func detectHistoryMessageTypeAndMedia(msg *waE2E.Message) (msgType string, hasMedia bool, fname string, mimeType string) {
	msg = unwrapMessage(msg)
	if msg == nil {
		return "text", false, "", ""
	}
	switch {
	case msg.GetImageMessage() != nil:
		return "image", true, "", msg.GetImageMessage().GetMimetype()
	case msg.GetVideoMessage() != nil:
		return "video", true, "", msg.GetVideoMessage().GetMimetype()
	case msg.GetAudioMessage() != nil:
		return "audio", true, "", msg.GetAudioMessage().GetMimetype()
	case msg.GetDocumentMessage() != nil:
		dm := msg.GetDocumentMessage()
		return "document", true, dm.GetFileName(), dm.GetMimetype()
	case msg.GetStickerMessage() != nil:
		return "sticker", true, "", msg.GetStickerMessage().GetMimetype()
	case msg.GetLocationMessage() != nil:
		return "location", false, "", ""
	case msg.GetContactMessage() != nil:
		return "contact", false, "", ""
	default:
		return "text", false, "", ""
	}
}

func (m *BridgeManager) broadcastChatsSynced(source string) {
	if m.hub != nil {
		m.hub.Broadcast("chats_synced", m.AccountID(), map[string]interface{}{
			"source": source,
			"ts":     time.Now().Unix(),
		})
	}
}

func (m *BridgeManager) persistLIDPair(ctx context.Context, cli *whatsmeow.Client, rawLID, rawPN string) {
	lidStr := strings.TrimSpace(rawLID)
	pnStr := strings.TrimSpace(rawPN)
	if lidStr == "" || pnStr == "" {
		return
	}
	lid, lerr := types.ParseJID(lidStr)
	pn, perr := types.ParseJID(pnStr)
	if lerr != nil || perr != nil {
		return
	}
	if (lid.Server != types.HiddenUserServer && lid.Server != types.HostedLIDServer) || pn.Server != types.DefaultUserServer || pn.User == "" {
		return
	}
	lidNonAD := lid.ToNonAD()
	pnNonAD := pn.ToNonAD()
	if cli != nil && cli.Store != nil && cli.Store.LIDs != nil {
		_ = cli.Store.LIDs.PutLIDMapping(ctx, lidNonAD, pnNonAD)
	}
	if m.meta != nil {
		_ = m.meta.MergeChatJID(m.AccountID(), lidNonAD.String(), pnNonAD.String())
	}
}

func (m *BridgeManager) handleHistorySync(cli *whatsmeow.Client, evt *events.HistorySync) {
	if evt == nil || evt.Data == nil || m.meta == nil {
		return
	}
	ctx := context.Background()

	// Persist PhoneNumberToLID mappings from history sync first so subsequent lookups resolve cleanly
	for _, mp := range evt.Data.GetPhoneNumberToLidMappings() {
		if mp == nil {
			continue
		}
		m.persistLIDPair(ctx, cli, mp.GetLidJID(), mp.GetPnJID())
	}

	// Import pushnames for individual contacts
	for _, pn := range evt.Data.GetPushnames() {
		if pn == nil {
			continue
		}
		jid := normalizeChatJID(ctx, cli, pn.GetID(), "")
		if jid.IsEmpty() || jid.Server == types.GroupServer || jid.Server == types.NewsletterServer {
			continue
		}
		if name := strings.TrimSpace(pn.GetPushname()); name != "" {
			_ = m.meta.UpdateChatName(m.AccountID(), jid.String(), name, false)
		}
	}

	convs := evt.Data.GetConversations()
	importedChats := 0
	importedMsgs := 0

	for _, conv := range convs {
		if conv == nil {
			continue
		}
		m.persistLIDPair(ctx, cli, conv.GetLidJID(), conv.GetPnJID())
		m.persistLIDPair(ctx, cli, conv.GetID(), conv.GetPnJID())
		m.persistLIDPair(ctx, cli, conv.GetLidJID(), conv.GetID())
		chatJID := normalizeChatJID(ctx, cli, conv.GetID(), conv.GetPnJID())
		if chatJID.IsEmpty() {
			continue
		}
		isChannel := chatJID.Server == types.NewsletterServer
		isGroup := chatJID.Server == types.GroupServer

		name := firstNonEmpty(conv.GetDisplayName(), conv.GetName())
		if name == "" {
			if isGroup || isChannel {
				name = m.resolveChatName(ctx, chatJID)
			} else {
				name = resolveContactDisplayName(ctx, cli, chatJID)
			}
		}

		lastTS := int64(conv.GetConversationTimestamp())
		if int64(conv.GetLastMsgTimestamp()) > lastTS {
			lastTS = int64(conv.GetLastMsgTimestamp())
		}

		pinVal := int64(conv.GetPinned())
		err := m.meta.UpsertChatMeta(StoredChat{
			AccountID:    m.AccountID(),
			ChatJID:      chatJID.String(),
			Name:         name,
			IsGroup:      isGroup,
			IsChannel:    isChannel,
			LastTS:       lastTS,
			UnreadCount:  int(conv.GetUnreadCount()),
			Archived:     conv.GetArchived(),
			Pinned:       pinVal > 0,
			PinnedAt:     pinVal,
			MuteEndTime:  int64(conv.GetMuteEndTime()),
			MarkedUnread: conv.GetMarkedAsUnread(),
		})
		if err == nil {
			importedChats++
		}

		// Import up to the latest 30 messages for each synced conversation
		histMsgs := conv.GetMessages()
		start := 0
		if len(histMsgs) > 30 {
			start = len(histMsgs) - 30
		}
		for _, hm := range histMsgs[start:] {
			if hm == nil || hm.GetMessage() == nil {
				continue
			}
			wmi := hm.GetMessage()
			key := wmi.GetKey()
			if key == nil || strings.TrimSpace(key.GetID()) == "" {
				continue
			}
			inner := unwrapMessage(wmi.GetMessage())
			body := extractMessageBody(inner)
			msgType, hasMedia, mFname, mMime := detectHistoryMessageTypeAndMedia(inner)
			if body == "" && !hasMedia && msgType == "text" {
				continue
			}
			sender := ""
			if part := strings.TrimSpace(key.GetParticipant()); part != "" {
				if pj := normalizeChatJID(ctx, cli, part, ""); !pj.IsEmpty() {
					sender = pj.User
				}
			} else if !key.GetFromMe() && !isGroup && !isChannel {
				sender = chatJID.User
			}

			ts := int64(wmi.GetMessageTimestamp())
			if ts <= 0 {
				ts = lastTS
			}
			if uErr := m.meta.UpsertHistoricalMessage(StoredChatMessage{
				AccountID:     m.AccountID(),
				MessageID:     key.GetID(),
				ChatJID:       chatJID.String(),
				Sender:        sender,
				SenderName:    strings.TrimSpace(wmi.GetPushName()),
				Body:          body,
				MsgType:       msgType,
				FromMe:        key.GetFromMe(),
				Timestamp:     ts,
				HasMedia:      hasMedia,
				MediaFilename: mFname,
				MediaMimetype: mMime,
				MediaMetaJSON: extractMediaDownloadMeta(inner),
				ChatName:      name,
				IsGroup:       isGroup,
				IsChannel:     isChannel,
			}); uErr == nil {
				importedMsgs++
			}
		}
	}

	if importedChats > 0 || importedMsgs > 0 {
		m.logs.Add("info", fmt.Sprintf("[%s] HistorySync: synced %d chats and %d messages", m.AccountID(), importedChats, importedMsgs))
		m.broadcastChatsSynced("history_sync")
	}
}

func (m *BridgeManager) handleArchiveEvent(cli *whatsmeow.Client, evt *events.Archive) {
	if evt == nil || evt.Action == nil || m.meta == nil {
		return
	}
	jid := normalizeChatJID(context.Background(), cli, evt.JID.String(), "")
	if jid.IsEmpty() {
		return
	}
	_ = m.meta.SetChatArchived(m.AccountID(), jid.String(), evt.Action.GetArchived())
	if !evt.FromFullSync {
		m.broadcastChatsSynced("archive")
	}
}

func (m *BridgeManager) handlePinEvent(cli *whatsmeow.Client, evt *events.Pin) {
	if evt == nil || evt.Action == nil || m.meta == nil {
		return
	}
	jid := normalizeChatJID(context.Background(), cli, evt.JID.String(), "")
	if jid.IsEmpty() {
		return
	}
	pinned := evt.Action.GetPinned()
	pinnedAt := evt.Timestamp.Unix()
	if !pinned {
		pinnedAt = 0
	} else if pinnedAt <= 0 {
		pinnedAt = time.Now().Unix()
	}
	_ = m.meta.SetChatPinned(m.AccountID(), jid.String(), pinned, pinnedAt)
	if !evt.FromFullSync {
		m.broadcastChatsSynced("pin")
	}
}

func (m *BridgeManager) handleMuteEvent(cli *whatsmeow.Client, evt *events.Mute) {
	if evt == nil || evt.Action == nil || m.meta == nil {
		return
	}
	jid := normalizeChatJID(context.Background(), cli, evt.JID.String(), "")
	if jid.IsEmpty() {
		return
	}
	muteEnd := int64(0)
	if evt.Action.GetMuted() {
		muteEnd = evt.Action.GetMuteEndTimestamp()
		if muteEnd == 0 {
			muteEnd = -1
		}
	}
	_ = m.meta.SetChatMuted(m.AccountID(), jid.String(), muteEnd)
	if !evt.FromFullSync {
		m.broadcastChatsSynced("mute")
	}
}

func (m *BridgeManager) handleMarkChatAsReadEvent(cli *whatsmeow.Client, evt *events.MarkChatAsRead) {
	if evt == nil || evt.Action == nil || m.meta == nil {
		return
	}
	jid := normalizeChatJID(context.Background(), cli, evt.JID.String(), "")
	if jid.IsEmpty() {
		return
	}
	_ = m.meta.SetChatReadState(m.AccountID(), jid.String(), evt.Action.GetRead())
	if !evt.FromFullSync {
		m.broadcastChatsSynced("mark_read")
	}
}

func isSelfReadReceipt(cli *whatsmeow.Client, evt *events.Receipt) bool {
	if evt == nil {
		return false
	}
	switch evt.Type {
	case types.ReceiptTypeReadSelf, types.ReceiptTypePlayedSelf:
		return true
	case types.ReceiptTypeRead, types.ReceiptTypePlayed:
		if evt.IsFromMe {
			return true
		}
		if cli != nil && cli.Store != nil {
			senderUser := evt.Sender.ToNonAD().User
			if senderUser != "" {
				if cli.Store.ID != nil && senderUser == cli.Store.ID.ToNonAD().User {
					return true
				}
				if !cli.Store.LID.IsEmpty() && senderUser == cli.Store.LID.ToNonAD().User {
					return true
				}
			}
		}
		return false
	default:
		return false
	}
}

func (m *BridgeManager) handleReceiptEvent(cli *whatsmeow.Client, evt *events.Receipt) {
	if evt == nil || m.meta == nil || !isSelfReadReceipt(cli, evt) {
		return
	}
	if evt.Chat == types.StatusBroadcastJID || evt.Chat.Server == types.BroadcastServer {
		return
	}
	ctx := context.Background()
	pnHint := ""
	if evt.RecipientAlt.Server == types.DefaultUserServer && evt.RecipientAlt.User != "" {
		pnHint = evt.RecipientAlt.String()
	} else if evt.SenderAlt.Server == types.DefaultUserServer && evt.Chat.User == evt.Sender.User {
		pnHint = evt.SenderAlt.String()
	}
	jid := normalizeChatJID(ctx, cli, evt.Chat.String(), pnHint)
	if jid.IsEmpty() {
		jid = evt.Chat.ToNonAD()
	}
	if jid.IsEmpty() {
		return
	}
	_ = m.meta.MarkChatRead(m.AccountID(), jid.String())
	m.broadcastChatsSynced("read_self")
}

func (m *BridgeManager) handleContactEvent(cli *whatsmeow.Client, evt *events.Contact) {
	if evt == nil || evt.Action == nil || m.meta == nil {
		return
	}
	ctx := context.Background()
	m.persistLIDPair(ctx, cli, evt.Action.GetLidJID(), evt.JID.String())
	m.persistLIDPair(ctx, cli, evt.JID.String(), evt.Action.GetPnJID())
	m.persistLIDPair(ctx, cli, evt.Action.GetLidJID(), evt.Action.GetPnJID())
	jid := normalizeChatJID(ctx, cli, evt.JID.String(), evt.Action.GetPnJID())
	if jid.IsEmpty() {
		return
	}
	name := firstNonEmpty(evt.Action.GetFullName(), evt.Action.GetFirstName(), evt.Action.GetUsername())
	if name == "" {
		return
	}
	createIfMissing := false
	_ = m.meta.UpdateChatName(m.AccountID(), jid.String(), name, createIfMissing)
	if !evt.FromFullSync {
		m.broadcastChatsSynced("contact")
	}
}

func (m *BridgeManager) handleLabelEditEvent(evt *events.LabelEdit) {
	if evt == nil || evt.Action == nil || m.meta == nil || strings.TrimSpace(evt.LabelID) == "" {
		return
	}
	listType := evt.Action.GetType().String()
	name := strings.TrimSpace(evt.Action.GetName())
	deleted := evt.Action.GetDeleted()
	isActive := !deleted
	if evt.Action.IsActive != nil {
		isActive = evt.Action.GetIsActive() && !deleted
	}
	if name == "" {
		switch listType {
		case "FAVORITES":
			name = "Favoritos"
		case "COMMUNITY":
			name = "Comunidades"
		case "CHANNELS":
			name = "Canales"
		}
	}
	switch listType {
	case "UNREAD", "GROUPS", "ONE_ON_ONE", "ARCHIVED", "NONE":
		// Fixed UI tabs or system presets (even localized like "No leídos" / "Grupos") should not duplicate built-in chips
		isActive = false
	}
	_ = m.meta.UpsertChatList(StoredChatList{
		AccountID:  m.AccountID(),
		ListID:     evt.LabelID,
		Name:       name,
		ListType:   listType,
		Color:      evt.Action.GetColor(),
		OrderIndex: evt.Action.GetOrderIndex(),
		IsActive:   isActive,
		Deleted:    deleted,
	})
	if !evt.FromFullSync {
		m.broadcastChatsSynced("label_edit")
	}
}

func (m *BridgeManager) handleRawAppStateEvent(cli *whatsmeow.Client, evt *events.AppState) {
	if evt == nil || evt.SyncActionValue == nil || m.meta == nil {
		return
	}
	ctx := context.Background()
	if favAct := evt.GetFavoritesAction(); favAct != nil {
		_ = m.meta.UpsertChatList(StoredChatList{
			AccountID:  m.AccountID(),
			ListID:     "favorites",
			Name:       "Favoritos",
			ListType:   "FAVORITES",
			OrderIndex: -1,
			IsActive:   true,
			Deleted:    false,
		})
		favs := favAct.GetFavorites()
		jids := make([]string, 0, len(favs))
		for _, f := range favs {
			if f == nil || strings.TrimSpace(f.GetID()) == "" {
				continue
			}
			norm := normalizeChatJID(ctx, cli, f.GetID(), "")
			if !norm.IsEmpty() {
				jids = append(jids, norm.String())
			} else {
				jids = append(jids, strings.TrimSpace(f.GetID()))
			}
		}
		_ = m.meta.ReplaceChatListMembers(m.AccountID(), "favorites", jids)
		for _, cj := range jids {
			if parsed, perr := types.ParseJID(cj); perr == nil && !parsed.IsEmpty() {
				var disp string
				if parsed.Server == types.GroupServer || parsed.Server == types.NewsletterServer {
					disp = m.resolveChatName(ctx, parsed)
				} else {
					disp = resolveContactDisplayName(ctx, cli, parsed)
				}
				if disp != "" {
					_ = m.meta.UpdateChatName(m.AccountID(), parsed.String(), disp, true)
				}
			}
		}
		m.broadcastChatsSynced("favorites")
	}
	if reord := evt.GetLabelReorderingAction(); reord != nil && len(reord.GetSortedLabelIDs()) > 0 {
		_ = m.meta.UpdateChatListOrder(m.AccountID(), reord.GetSortedLabelIDs())
		m.broadcastChatsSynced("label_reordering")
	}
}

func (m *BridgeManager) handleLabelAssociationChatEvent(cli *whatsmeow.Client, evt *events.LabelAssociationChat) {
	if evt == nil || evt.Action == nil || m.meta == nil || strings.TrimSpace(evt.LabelID) == "" {
		return
	}
	ctx := context.Background()
	jid := normalizeChatJID(ctx, cli, evt.JID.String(), "")
	if jid.IsEmpty() {
		return
	}
	labeled := evt.Action.GetLabeled()
	_ = m.meta.SetChatListMember(m.AccountID(), evt.LabelID, jid.String(), labeled)
	if labeled {
		var disp string
		if jid.Server == types.GroupServer || jid.Server == types.NewsletterServer {
			disp = m.resolveChatName(ctx, jid)
		} else {
			disp = resolveContactDisplayName(ctx, cli, jid)
		}
		if disp != "" {
			_ = m.meta.UpdateChatName(m.AccountID(), jid.String(), disp, true)
		}
	}
	if !evt.FromFullSync {
		m.broadcastChatsSynced("label_association")
	}
}

func (m *BridgeManager) ReconcileLIDMappings(ctx context.Context, cli *whatsmeow.Client) int {
	if m.meta == nil || cli == nil || cli.Store == nil || cli.Store.LIDs == nil {
		return 0
	}
	lidJIDs, err := m.meta.ListLIDChatJIDs(m.AccountID())
	if err != nil || len(lidJIDs) == 0 {
		return 0
	}
	merged := 0
	for _, raw := range lidJIDs {
		parsed, perr := types.ParseJID(raw)
		if perr != nil {
			continue
		}
		pn, lerr := cli.Store.LIDs.GetPNForLID(ctx, parsed)
		if lerr != nil || pn.Server != types.DefaultUserServer || pn.User == "" {
			continue
		}
		if m.meta.MergeChatJID(m.AccountID(), raw, pn.ToNonAD().String()) == nil {
			merged++
		}
	}
	return merged
}

func (m *BridgeManager) SyncAppStateAndContacts(ctx context.Context, fullSync bool) (int, int, error) {
	m.mu.RLock()
	cli := m.client
	m.mu.RUnlock()
	if cli == nil || !cli.IsConnected() || !cli.IsLoggedIn() {
		return 0, 0, fmt.Errorf("WhatsApp not connected")
	}

	patches := []appstate.WAPatchName{
		appstate.WAPatchCriticalBlock,
		appstate.WAPatchCriticalUnblockLow,
		appstate.WAPatchRegularHigh,
		appstate.WAPatchRegular,
		appstate.WAPatchRegularLow,
	}
	for _, p := range patches {
		if ctx.Err() != nil {
			break
		}
		if err := cli.FetchAppState(ctx, p, fullSync, false); err != nil {
			m.logs.Add("warn", fmt.Sprintf("[%s] FetchAppState(%s) warning: %v", m.AccountID(), p, err))
		}
	}

	// Reconcile any @lid chat or list-member rows whose PN mapping is now known
	m.ReconcileLIDMappings(ctx, cli)

	// Refresh groups cache so group names resolve cleanly
	if groups, gErr := m.ListGroups(ctx, false); gErr == nil && m.meta != nil {
		for _, g := range groups {
			if strings.TrimSpace(g.Name) != "" {
				_ = m.meta.UpdateChatName(m.AccountID(), g.JID, g.Name, false)
			}
		}
	}

	// Populate individual 1:1 contacts from whatsmeow's local store
	if m.meta != nil && cli.Store != nil && cli.Store.Contacts != nil {
		if contacts, err := cli.Store.Contacts.GetAllContacts(ctx); err == nil {
			ownUser := ""
			if cli.Store.ID != nil {
				ownUser = cli.Store.ID.User
			}
			for rawJID, info := range contacts {
				jid := normalizeChatJID(ctx, cli, rawJID.String(), "")
				if jid.IsEmpty() || (ownUser != "" && jid.User == ownUser) {
					continue
				}
				name := firstNonEmpty(info.FullName, info.FirstName, info.BusinessName, info.PushName)
				if name == "" {
					continue
				}
				if jid.Server == types.DefaultUserServer || jid.Server == types.HiddenUserServer || jid.Server == types.HostedLIDServer {
					_ = m.meta.UpdateChatName(m.AccountID(), jid.String(), name, false)
				}
				rawNonAD := rawJID.ToNonAD()
				if rawNonAD.String() != jid.String() && (rawNonAD.Server == types.HiddenUserServer || rawNonAD.Server == types.HostedLIDServer) {
					_ = m.meta.UpdateChatName(m.AccountID(), rawNonAD.String(), name, false)
				}
			}
		}
	}

	chats, _ := m.meta.ListChats(m.AccountID(), 500)
	lists, _ := m.meta.ListChatLists(m.AccountID())
	m.broadcastChatsSynced("manual_sync")
	return len(chats), len(lists), nil
}

func (m *BridgeManager) autoSyncOnConnect() {
	time.Sleep(3 * time.Second)
	if !m.IsConnected() {
		return
	}
	syncSchemaKey := "appstate_list_sync_v:" + m.AccountID()
	fullSync := m.meta != nil && (!m.meta.HasChatLists(m.AccountID()) || m.meta.GetMetaKV(syncSchemaKey) != "2.6.1")
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	chatsCnt, listsCnt, err := m.SyncAppStateAndContacts(ctx, fullSync)
	if err == nil {
		if m.meta != nil {
			_ = m.meta.SetMetaKV(syncSchemaKey, "2.6.1")
		}
		archivedCount := 0
		var listNames []string
		if m.meta != nil {
			archivedCount = m.meta.CountArchivedChats(m.AccountID())
			if activeLists, lerr := m.meta.ListChatLists(m.AccountID()); lerr == nil {
				for _, l := range activeLists {
					if strings.TrimSpace(l.Name) != "" {
						listNames = append(listNames, fmt.Sprintf("%s(%d)", l.Name, l.Count))
					}
				}
			}
		}
		m.logs.Add("info", fmt.Sprintf("[%s] AppState & Contacts synced (chats=%d, lists=%d %v, archived=%d, full=%v)", m.AccountID(), chatsCnt, listsCnt, listNames, archivedCount, fullSync))
	}
}

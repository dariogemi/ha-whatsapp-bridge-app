package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type StoredPoll struct {
	MessageID string   `json:"message_id"`
	AccountID string   `json:"account_id"`
	ChatJID   string   `json:"chat_jid"`
	Question  string   `json:"question"`
	Options   []string `json:"options"`
	ActionIDs []string `json:"action_ids"`
	CreatedAt int64    `json:"created_at"`
}

type StoredEvent struct {
	ID        int64           `json:"id"`
	AccountID string          `json:"account_id"`
	EventType string          `json:"event_type"`
	Payload   json.RawMessage `json:"payload"`
	CreatedAt int64           `json:"created_at"`
}

type StoredChat struct {
	AccountID       string   `json:"account_id"`
	ChatJID         string   `json:"chat_jid"`
	Name            string   `json:"name"`
	IsGroup         bool     `json:"is_group"`
	IsChannel       bool     `json:"is_channel"`
	LastMessage     string   `json:"last_message"`
	LastMessageType string   `json:"last_message_type"`
	LastFromMe      bool     `json:"last_from_me"`
	LastTS          int64    `json:"last_ts"`
	UnreadCount     int      `json:"unread_count"`
	Archived        bool     `json:"archived"`
	Pinned          bool     `json:"pinned"`
	PinnedAt        int64    `json:"pinned_at,omitempty"`
	MuteEndTime     int64    `json:"mute_end_time,omitempty"`
	MarkedUnread    bool     `json:"marked_unread,omitempty"`
	AIExcluded      bool     `json:"ai_excluded,omitempty"`
	ListIDs         []string `json:"list_ids,omitempty"`
}

type StoredChatList struct {
	AccountID  string `json:"account_id"`
	ListID     string `json:"list_id"`
	Name       string `json:"name"`
	ListType   string `json:"list_type"`
	Color      int32  `json:"color"`
	OrderIndex int32  `json:"order_index"`
	IsActive   bool   `json:"is_active"`
	Deleted    bool   `json:"-"`
	Count      int    `json:"count"`
}

type StoredChatMessage struct {
	ID            int64             `json:"id"`
	AccountID     string            `json:"account_id"`
	MessageID     string            `json:"message_id"`
	ChatJID       string            `json:"chat_jid"`
	Sender        string            `json:"sender"`
	SenderName    string            `json:"sender_name"`
	Body          string            `json:"body"`
	MsgType       string            `json:"msg_type"`
	FromMe        bool              `json:"from_me"`
	Timestamp     int64             `json:"timestamp"`
	HasMedia       bool              `json:"has_media"`
	MediaAvailable bool              `json:"media_available"`
	MediaPath      string            `json:"-"`
	MediaFilename string            `json:"media_filename,omitempty"`
	MediaMimetype string            `json:"media_mimetype,omitempty"`
	MediaMetaJSON string            `json:"-"`
	Transcript    string            `json:"transcript,omitempty"`
	ReplyToID     string            `json:"reply_to_id,omitempty"`
	Reactions     map[string]string `json:"reactions,omitempty"`
	ChatName      string            `json:"-"`
	IsGroup       bool              `json:"-"`
	IsChannel     bool              `json:"-"`
}

type MetaStore struct {
	db *sql.DB
}

func OpenMetaStore(dbPath string) (*MetaStore, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
		return nil, fmt.Errorf("create meta dir: %w", err)
	}
	dsn := fmt.Sprintf("file:%s?_journal_mode=WAL&_busy_timeout=5000", filepath.ToSlash(dbPath))
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, fmt.Errorf("open meta db: %w", err)
	}
	db.SetMaxOpenConns(1)

	schema := `
	CREATE TABLE IF NOT EXISTS polls (
		message_id TEXT PRIMARY KEY,
		account_id TEXT NOT NULL DEFAULT 'default',
		chat_jid TEXT NOT NULL,
		question TEXT NOT NULL,
		options_json TEXT NOT NULL,
		actions_json TEXT NOT NULL,
		created_at INTEGER NOT NULL
	);
	CREATE INDEX IF NOT EXISTS idx_polls_created_at ON polls(created_at);

	CREATE TABLE IF NOT EXISTS recent_events (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		account_id TEXT NOT NULL DEFAULT 'default',
		event_type TEXT NOT NULL,
		payload_json TEXT NOT NULL,
		created_at INTEGER NOT NULL
	);
	CREATE INDEX IF NOT EXISTS idx_recent_events_created_at ON recent_events(created_at);

	CREATE TABLE IF NOT EXISTS chats (
		account_id TEXT NOT NULL DEFAULT 'default',
		chat_jid TEXT NOT NULL,
		name TEXT NOT NULL DEFAULT '',
		is_group INTEGER NOT NULL DEFAULT 0,
		is_channel INTEGER NOT NULL DEFAULT 0,
		last_message TEXT NOT NULL DEFAULT '',
		last_message_type TEXT NOT NULL DEFAULT 'text',
		last_from_me INTEGER NOT NULL DEFAULT 0,
		last_ts INTEGER NOT NULL DEFAULT 0,
		unread_count INTEGER NOT NULL DEFAULT 0,
		archived INTEGER NOT NULL DEFAULT 0,
		pinned INTEGER NOT NULL DEFAULT 0,
		pinned_at INTEGER NOT NULL DEFAULT 0,
		mute_end_time INTEGER NOT NULL DEFAULT 0,
		marked_unread INTEGER NOT NULL DEFAULT 0,
		ai_excluded INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY (account_id, chat_jid)
	);
	CREATE INDEX IF NOT EXISTS idx_chats_account_ts ON chats(account_id, last_ts DESC);

	CREATE TABLE IF NOT EXISTS chat_lists (
		account_id TEXT NOT NULL DEFAULT 'default',
		list_id TEXT NOT NULL,
		name TEXT NOT NULL DEFAULT '',
		list_type TEXT NOT NULL DEFAULT 'CUSTOM',
		color INTEGER NOT NULL DEFAULT 0,
		order_index INTEGER NOT NULL DEFAULT 0,
		is_active INTEGER NOT NULL DEFAULT 1,
		deleted INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY (account_id, list_id)
	);

	CREATE TABLE IF NOT EXISTS chat_list_members (
		account_id TEXT NOT NULL DEFAULT 'default',
		list_id TEXT NOT NULL,
		chat_jid TEXT NOT NULL,
		PRIMARY KEY (account_id, list_id, chat_jid)
	);
	CREATE INDEX IF NOT EXISTS idx_chat_list_members_chat ON chat_list_members(account_id, chat_jid);

	CREATE TABLE IF NOT EXISTS messages (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		account_id TEXT NOT NULL DEFAULT 'default',
		message_id TEXT NOT NULL,
		chat_jid TEXT NOT NULL,
		sender TEXT NOT NULL DEFAULT '',
		sender_name TEXT NOT NULL DEFAULT '',
		body TEXT NOT NULL DEFAULT '',
		msg_type TEXT NOT NULL DEFAULT 'text',
		from_me INTEGER NOT NULL DEFAULT 0,
		timestamp INTEGER NOT NULL DEFAULT 0,
		has_media INTEGER NOT NULL DEFAULT 0,
		media_path TEXT NOT NULL DEFAULT '',
		media_filename TEXT NOT NULL DEFAULT '',
		media_mimetype TEXT NOT NULL DEFAULT '',
		media_meta_json TEXT NOT NULL DEFAULT '',
		transcript TEXT NOT NULL DEFAULT '',
		reply_to_id TEXT NOT NULL DEFAULT '',
		reactions_json TEXT NOT NULL DEFAULT '{}',
		UNIQUE(account_id, message_id)
	);
	CREATE INDEX IF NOT EXISTS idx_messages_chat_ts ON messages(account_id, chat_jid, timestamp DESC, id DESC);

	CREATE TABLE IF NOT EXISTS meta_kv (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL DEFAULT ''
	);
	`
	if _, err := db.Exec(schema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("init meta schema: %w", err)
	}

	migrations := []string{
		`ALTER TABLE chats ADD COLUMN archived INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE chats ADD COLUMN pinned INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE chats ADD COLUMN pinned_at INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE chats ADD COLUMN mute_end_time INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE chats ADD COLUMN marked_unread INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE chats ADD COLUMN ai_excluded INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE messages ADD COLUMN media_meta_json TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE messages ADD COLUMN transcript TEXT NOT NULL DEFAULT ''`,
		`UPDATE chats SET last_ts = last_ts / 1000 WHERE last_ts > 1000000000000`,
		`UPDATE chats SET pinned_at = pinned_at / 1000 WHERE pinned_at > 1000000000000`,
		`DELETE FROM chats WHERE last_ts = 0 AND last_message = '' AND pinned = 0 AND archived = 0 AND unread_count = 0 AND marked_unread = 0 AND is_group = 0 AND is_channel = 0 AND NOT EXISTS (SELECT 1 FROM chat_list_members clm WHERE clm.account_id = chats.account_id AND clm.chat_jid = chats.chat_jid)`,
		`UPDATE chat_lists SET name = 'Favoritos' WHERE list_type = 'FAVORITES' AND TRIM(name) = ''`,
		`UPDATE chat_lists SET is_active = 0 WHERE list_type IN ('UNREAD', 'GROUPS', 'ONE_ON_ONE', 'ARCHIVED', 'NONE')`,
		`INSERT OR IGNORE INTO chats (account_id, chat_jid, is_group, is_channel)
		 SELECT DISTINCT clm.account_id, clm.chat_jid,
		        CASE WHEN clm.chat_jid LIKE '%@g.us' THEN 1 ELSE 0 END,
		        CASE WHEN clm.chat_jid LIKE '%@newsletter' THEN 1 ELSE 0 END
		 FROM chat_list_members clm
		 JOIN chat_lists cl ON cl.account_id = clm.account_id AND cl.list_id = clm.list_id
		 WHERE cl.deleted = 0 AND cl.is_active = 1`,
	}
	for _, ddl := range migrations {
		_, _ = db.Exec(ddl)
	}

	ms := &MetaStore{db: db}
	ms.reconcileInflatedUnreadOnce()
	return ms, nil
}

// reconcileInflatedUnreadOnce repairs legacy inflated unread_count values on upgrade to v2.12.1.
func (s *MetaStore) reconcileInflatedUnreadOnce() {
	if s == nil || s.db == nil {
		return
	}
	const kvKey = "unread_reconcile_v2_12_1"
	if s.GetMetaKV(kvKey) == "done" {
		return
	}
	s.ReconcileUnreadCounts()
	_ = s.SetMetaKV(kvKey, "done")
}

// ReconcileUnreadCounts resets unread_count on chats whose latest message is from the user
// and caps remaining positive unread counts to the number of real incoming messages received
// after the user's latest reply in that chat.
func (s *MetaStore) ReconcileUnreadCounts() {
	if s == nil || s.db == nil {
		return
	}
	// 1. Chats where we sent the last message cannot have unacknowledged incoming unread messages
	_, _ = s.db.Exec(`UPDATE chats SET unread_count = 0 WHERE last_from_me = 1 AND unread_count > 0`)

	// 2. Cap remaining positive unread counts against actual incoming messages since our last reply
	rows, err := s.db.Query(`SELECT account_id, chat_jid, unread_count FROM chats WHERE unread_count > 0`)
	if err != nil {
		return
	}
	type chatRow struct {
		accID  string
		jid    string
		unread int
	}
	var targets []chatRow
	for rows.Next() {
		var r chatRow
		if err := rows.Scan(&r.accID, &r.jid, &r.unread); err == nil {
			targets = append(targets, r)
		}
	}
	_ = rows.Close()

	for _, t := range targets {
		var totalMsgs int
		if err := s.db.QueryRow(
			`SELECT COUNT(*) FROM messages WHERE account_id = ? AND chat_jid = ?`,
			t.accID, t.jid,
		).Scan(&totalMsgs); err != nil || totalMsgs == 0 {
			continue
		}
		var lastOwnTS int64
		_ = s.db.QueryRow(
			`SELECT COALESCE(MAX(timestamp), 0) FROM messages WHERE account_id = ? AND chat_jid = ? AND from_me = 1`,
			t.accID, t.jid,
		).Scan(&lastOwnTS)

		var realUnread int
		if err := s.db.QueryRow(
			`SELECT COUNT(*) FROM messages
			 WHERE account_id = ? AND chat_jid = ? AND from_me = 0 AND timestamp > ?
			   AND (TRIM(body) != '' OR has_media = 1 OR msg_type != 'text')`,
			t.accID, t.jid, lastOwnTS,
		).Scan(&realUnread); err == nil && realUnread < t.unread {
			_, _ = s.db.Exec(
				`UPDATE chats SET unread_count = ? WHERE account_id = ? AND chat_jid = ?`,
				realUnread, t.accID, t.jid,
			)
		}
	}
}

func (s *MetaStore) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *MetaStore) GetMetaKV(key string) string {
	if s == nil || s.db == nil || strings.TrimSpace(key) == "" {
		return ""
	}
	var val string
	if err := s.db.QueryRow(`SELECT value FROM meta_kv WHERE key = ?`, strings.TrimSpace(key)).Scan(&val); err != nil {
		return ""
	}
	return val
}

func (s *MetaStore) SetMetaKV(key, value string) error {
	if s == nil || s.db == nil || strings.TrimSpace(key) == "" {
		return nil
	}
	_, err := s.db.Exec(
		`INSERT INTO meta_kv (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		strings.TrimSpace(key), value,
	)
	return err
}

func (s *MetaStore) SavePoll(messageID, accountID, chatJID, question string, options, actionIDs []string) error {
	if s == nil || s.db == nil || messageID == "" {
		return nil
	}
	if accountID == "" {
		accountID = defaultAccountID
	}
	if actionIDs == nil {
		actionIDs = []string{}
	}
	optJSON, err := json.Marshal(options)
	if err != nil {
		return err
	}
	actJSON, err := json.Marshal(actionIDs)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(
		`INSERT OR REPLACE INTO polls (message_id, account_id, chat_jid, question, options_json, actions_json, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		messageID, accountID, chatJID, question, string(optJSON), string(actJSON), time.Now().Unix(),
	)
	return err
}

func (s *MetaStore) GetPoll(messageID string) (*StoredPoll, error) {
	if s == nil || s.db == nil || messageID == "" {
		return nil, sql.ErrNoRows
	}
	row := s.db.QueryRow(
		`SELECT message_id, account_id, chat_jid, question, options_json, actions_json, created_at
		 FROM polls WHERE message_id = ?`,
		messageID,
	)
	var p StoredPoll
	var optJSON, actJSON string
	if err := row.Scan(&p.MessageID, &p.AccountID, &p.ChatJID, &p.Question, &optJSON, &actJSON, &p.CreatedAt); err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(optJSON), &p.Options)
	_ = json.Unmarshal([]byte(actJSON), &p.ActionIDs)
	return &p, nil
}

func ResolvePollHashes(poll *StoredPoll, hashes [][]byte) ([]string, []string) {
	if poll == nil {
		return []string{}, []string{}
	}
	names := make([]string, 0, len(hashes))
	actions := make([]string, 0, len(hashes))
	for _, h := range hashes {
		if len(h) != sha256.Size {
			continue
		}
		for idx, opt := range poll.Options {
			sum := sha256.Sum256([]byte(opt))
			if string(sum[:]) == string(h) {
				names = append(names, opt)
				if idx < len(poll.ActionIDs) && poll.ActionIDs[idx] != "" {
					actions = append(actions, poll.ActionIDs[idx])
				}
				break
			}
		}
	}
	return names, actions
}

func (s *MetaStore) RecordEvent(accountID, eventType string, payload interface{}) error {
	if s == nil || s.db == nil {
		return nil
	}
	if accountID == "" {
		accountID = defaultAccountID
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if _, err := s.db.Exec(
		`INSERT INTO recent_events (account_id, event_type, payload_json, created_at) VALUES (?, ?, ?, ?)`,
		accountID, eventType, string(raw), time.Now().Unix(),
	); err != nil {
		return err
	}
	// Keep recent_events bounded to latest 300 entries
	_, _ = s.db.Exec(`DELETE FROM recent_events WHERE id NOT IN (SELECT id FROM recent_events ORDER BY id DESC LIMIT 300)`)
	return nil
}

func (s *MetaStore) ListRecentEvents(limit int) ([]StoredEvent, error) {
	if s == nil || s.db == nil {
		return []StoredEvent{}, nil
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.Query(
		`SELECT id, account_id, event_type, payload_json, created_at FROM recent_events ORDER BY id DESC LIMIT ?`,
		limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []StoredEvent
	for rows.Next() {
		var ev StoredEvent
		var raw string
		if err := rows.Scan(&ev.ID, &ev.AccountID, &ev.EventType, &raw, &ev.CreatedAt); err == nil {
			ev.Payload = json.RawMessage(raw)
			out = append(out, ev)
		}
	}
	if out == nil {
		out = []StoredEvent{}
	}
	return out, nil
}

func (s *MetaStore) CleanupOldPolls(days int) error {
	if s == nil || s.db == nil || days <= 0 {
		return nil
	}
	cutoff := time.Now().Add(-time.Duration(days) * 24 * time.Hour).Unix()
	_, err := s.db.Exec(`DELETE FROM polls WHERE created_at < ?`, cutoff)
	return err
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func normalizeUnixSeconds(ts int64) int64 {
	if ts > 1_000_000_000_000 {
		return ts / 1000
	}
	return ts
}

func (s *MetaStore) UpsertChatMessage(msg StoredChatMessage) error {
	if s == nil || s.db == nil || strings.TrimSpace(msg.MessageID) == "" || strings.TrimSpace(msg.ChatJID) == "" {
		return nil
	}
	accID := strings.TrimSpace(msg.AccountID)
	if accID == "" {
		accID = defaultAccountID
	}
	ts := normalizeUnixSeconds(msg.Timestamp)
	if ts <= 0 {
		ts = time.Now().Unix()
	}
	msgType := strings.TrimSpace(msg.MsgType)
	if msgType == "" {
		msgType = "text"
	}
	reactRaw := "{}"
	if len(msg.Reactions) > 0 {
		if b, err := json.Marshal(msg.Reactions); err == nil {
			reactRaw = string(b)
		}
	}

	var existed int
	_ = s.db.QueryRow(
		`SELECT 1 FROM messages WHERE account_id = ? AND message_id = ?`,
		accID, msg.MessageID,
	).Scan(&existed)

	_, err := s.db.Exec(
		`INSERT INTO messages (
			account_id, message_id, chat_jid, sender, sender_name, body, msg_type,
			from_me, timestamp, has_media, media_path, media_filename, media_mimetype,
			media_meta_json, reply_to_id, reactions_json
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(account_id, message_id) DO UPDATE SET
			body = CASE WHEN excluded.body != '' THEN excluded.body ELSE messages.body END,
			media_path = CASE WHEN excluded.media_path != '' THEN excluded.media_path ELSE messages.media_path END,
			media_filename = CASE WHEN excluded.media_filename != '' THEN excluded.media_filename ELSE messages.media_filename END,
			media_mimetype = CASE WHEN excluded.media_mimetype != '' THEN excluded.media_mimetype ELSE messages.media_mimetype END,
			media_meta_json = CASE WHEN excluded.media_meta_json != '' THEN excluded.media_meta_json ELSE messages.media_meta_json END`,
		accID, msg.MessageID, msg.ChatJID, msg.Sender, msg.SenderName, msg.Body, msgType,
		boolToInt(msg.FromMe), ts, boolToInt(msg.HasMedia), msg.MediaPath, msg.MediaFilename,
		msg.MediaMimetype, msg.MediaMetaJSON, msg.ReplyToID, reactRaw,
	)
	if err != nil {
		return err
	}

	preview := strings.TrimSpace(msg.Body)
	if preview == "" && msg.HasMedia {
		if msg.MediaFilename != "" {
			preview = "[" + msg.MediaFilename + "]"
		} else if msg.MediaMimetype != "" {
			preview = "[" + strings.Split(msg.MediaMimetype, "/")[0] + "]"
		} else {
			preview = "[media]"
		}
	} else if preview == "" {
		preview = "[" + msgType + "]"
	}
	if len(preview) > 160 {
		preview = preview[:160]
	}

	chatName := strings.TrimSpace(msg.ChatName)
	if chatName == "" && !msg.FromMe && !msg.IsGroup && !msg.IsChannel {
		chatName = strings.TrimSpace(msg.SenderName)
	}
	unreadDelta := 1
	if msg.FromMe || existed == 1 {
		unreadDelta = 0
	}

	_, err = s.db.Exec(
		`INSERT INTO chats (
			account_id, chat_jid, name, is_group, is_channel, last_message,
			last_message_type, last_from_me, last_ts, unread_count
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(account_id, chat_jid) DO UPDATE SET
			name = CASE WHEN excluded.name != '' THEN excluded.name ELSE chats.name END,
			is_group = CASE WHEN excluded.is_group = 1 THEN 1 ELSE chats.is_group END,
			is_channel = CASE WHEN excluded.is_channel = 1 THEN 1 ELSE chats.is_channel END,
			last_message = CASE WHEN excluded.last_ts >= chats.last_ts THEN excluded.last_message ELSE chats.last_message END,
			last_message_type = CASE WHEN excluded.last_ts >= chats.last_ts THEN excluded.last_message_type ELSE chats.last_message_type END,
			last_from_me = CASE WHEN excluded.last_ts >= chats.last_ts THEN excluded.last_from_me ELSE chats.last_from_me END,
			last_ts = CASE WHEN excluded.last_ts >= chats.last_ts THEN excluded.last_ts ELSE chats.last_ts END,
			unread_count = CASE
				WHEN excluded.last_from_me = 1 AND excluded.last_ts >= chats.last_ts THEN 0
				ELSE chats.unread_count + excluded.unread_count
			END,
			marked_unread = CASE
				WHEN excluded.last_from_me = 1 AND excluded.last_ts >= chats.last_ts THEN 0
				ELSE chats.marked_unread
			END`,
		accID, msg.ChatJID, chatName, boolToInt(msg.IsGroup), boolToInt(msg.IsChannel),
		preview, msgType, boolToInt(msg.FromMe), ts, unreadDelta,
	)
	if err != nil {
		return err
	}

	// Keep messages bounded to latest 5000 per account
	_, _ = s.db.Exec(
		`DELETE FROM messages WHERE account_id = ? AND id NOT IN (
			SELECT id FROM messages WHERE account_id = ? ORDER BY id DESC LIMIT 5000
		)`,
		accID, accID,
	)
	return nil
}

func (s *MetaStore) RecordReaction(accountID, chatJID, targetMsgID, sender, emoji string) error {
	if s == nil || s.db == nil || strings.TrimSpace(targetMsgID) == "" {
		return nil
	}
	accID := strings.TrimSpace(accountID)
	if accID == "" {
		accID = defaultAccountID
	}
	var raw string
	err := s.db.QueryRow(
		`SELECT reactions_json FROM messages WHERE account_id = ? AND message_id = ?`,
		accID, targetMsgID,
	).Scan(&raw)
	if err != nil {
		return nil
	}
	reactions := make(map[string]string)
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &reactions)
	}
	who := strings.TrimSpace(sender)
	if who == "" {
		who = "unknown"
	}
	if strings.TrimSpace(emoji) == "" {
		delete(reactions, who)
	} else {
		reactions[who] = emoji
	}
	encoded, err := json.Marshal(reactions)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(
		`UPDATE messages SET reactions_json = ? WHERE account_id = ? AND message_id = ?`,
		string(encoded), accID, targetMsgID,
	)
	return err
}

func (s *MetaStore) MarkChatRead(accountID, chatJID string) error {
	if s == nil || s.db == nil || strings.TrimSpace(chatJID) == "" {
		return nil
	}
	accID := strings.TrimSpace(accountID)
	if accID == "" {
		accID = defaultAccountID
	}
	_, err := s.db.Exec(
		`UPDATE chats SET unread_count = 0, marked_unread = 0 WHERE account_id = ? AND chat_jid = ?`,
		accID, chatJID,
	)
	return err
}

func normalizeAccountID(accountID string) string {
	accID := strings.TrimSpace(accountID)
	if accID == "" {
		return defaultAccountID
	}
	return accID
}

func chatMessagePreview(msg StoredChatMessage) string {
	preview := strings.TrimSpace(msg.Body)
	if preview == "" && msg.HasMedia {
		if msg.MediaFilename != "" {
			preview = "[" + msg.MediaFilename + "]"
		} else if msg.MediaMimetype != "" {
			preview = "[" + strings.Split(msg.MediaMimetype, "/")[0] + "]"
		} else {
			preview = "[media]"
		}
	} else if preview == "" {
		msgType := strings.TrimSpace(msg.MsgType)
		if msgType == "" {
			msgType = "text"
		}
		preview = "[" + msgType + "]"
	}
	if len(preview) > 160 {
		preview = preview[:160]
	}
	return preview
}

func (s *MetaStore) UpsertChatMeta(c StoredChat) error {
	if s == nil || s.db == nil || strings.TrimSpace(c.ChatJID) == "" {
		return nil
	}
	accID := normalizeAccountID(c.AccountID)
	isGrp := c.IsGroup || strings.HasSuffix(c.ChatJID, "@g.us")
	isCh := c.IsChannel || strings.HasSuffix(c.ChatJID, "@newsletter")
	msgType := strings.TrimSpace(c.LastMessageType)
	if msgType == "" {
		msgType = "text"
	}
	c.LastTS = normalizeUnixSeconds(c.LastTS)
	c.PinnedAt = normalizeUnixSeconds(c.PinnedAt)
	pinnedVal := boolToInt(c.Pinned || c.PinnedAt > 0)
	_, err := s.db.Exec(
		`INSERT INTO chats (
			account_id, chat_jid, name, is_group, is_channel, last_message,
			last_message_type, last_from_me, last_ts, unread_count,
			archived, pinned, pinned_at, mute_end_time, marked_unread
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(account_id, chat_jid) DO UPDATE SET
			name = CASE WHEN excluded.name != '' THEN excluded.name ELSE chats.name END,
			is_group = CASE WHEN excluded.is_group = 1 THEN 1 ELSE chats.is_group END,
			is_channel = CASE WHEN excluded.is_channel = 1 THEN 1 ELSE chats.is_channel END,
			last_message = CASE WHEN excluded.last_message != '' AND excluded.last_ts >= chats.last_ts THEN excluded.last_message ELSE chats.last_message END,
			last_message_type = CASE WHEN excluded.last_message != '' AND excluded.last_ts >= chats.last_ts THEN excluded.last_message_type ELSE chats.last_message_type END,
			last_from_me = CASE WHEN excluded.last_message != '' AND excluded.last_ts >= chats.last_ts THEN excluded.last_from_me ELSE chats.last_from_me END,
			last_ts = CASE WHEN excluded.last_ts > chats.last_ts THEN excluded.last_ts ELSE chats.last_ts END,
			unread_count = CASE WHEN excluded.last_ts >= chats.last_ts THEN excluded.unread_count ELSE chats.unread_count END,
			archived = excluded.archived,
			pinned = excluded.pinned,
			pinned_at = excluded.pinned_at,
			mute_end_time = excluded.mute_end_time,
			marked_unread = excluded.marked_unread`,
		accID, strings.TrimSpace(c.ChatJID), strings.TrimSpace(c.Name),
		boolToInt(isGrp), boolToInt(isCh), c.LastMessage, msgType,
		boolToInt(c.LastFromMe), c.LastTS, c.UnreadCount,
		boolToInt(c.Archived), pinnedVal, c.PinnedAt, c.MuteEndTime, boolToInt(c.MarkedUnread),
	)
	return err
}

func (s *MetaStore) UpsertHistoricalMessage(msg StoredChatMessage) error {
	if s == nil || s.db == nil || strings.TrimSpace(msg.MessageID) == "" || strings.TrimSpace(msg.ChatJID) == "" {
		return nil
	}
	accID := normalizeAccountID(msg.AccountID)
	ts := normalizeUnixSeconds(msg.Timestamp)
	if ts <= 0 {
		ts = time.Now().Unix()
	}
	msgType := strings.TrimSpace(msg.MsgType)
	if msgType == "" {
		msgType = "text"
	}
	reactRaw := "{}"
	if len(msg.Reactions) > 0 {
		if b, err := json.Marshal(msg.Reactions); err == nil {
			reactRaw = string(b)
		}
	}

	_, err := s.db.Exec(
		`INSERT INTO messages (
			account_id, message_id, chat_jid, sender, sender_name, body, msg_type,
			from_me, timestamp, has_media, media_path, media_filename, media_mimetype,
			media_meta_json, reply_to_id, reactions_json
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(account_id, message_id) DO UPDATE SET
			media_meta_json = CASE WHEN messages.media_meta_json = '' AND excluded.media_meta_json != '' THEN excluded.media_meta_json ELSE messages.media_meta_json END`,
		accID, msg.MessageID, msg.ChatJID, msg.Sender, msg.SenderName, msg.Body, msgType,
		boolToInt(msg.FromMe), ts, boolToInt(msg.HasMedia), msg.MediaPath, msg.MediaFilename,
		msg.MediaMimetype, msg.MediaMetaJSON, msg.ReplyToID, reactRaw,
	)
	if err != nil {
		return err
	}

	preview := chatMessagePreview(msg)
	chatName := strings.TrimSpace(msg.ChatName)
	if chatName == "" && !msg.FromMe && !msg.IsGroup && !msg.IsChannel {
		chatName = strings.TrimSpace(msg.SenderName)
	}
	isGrp := msg.IsGroup || strings.HasSuffix(msg.ChatJID, "@g.us")
	isCh := msg.IsChannel || strings.HasSuffix(msg.ChatJID, "@newsletter")

	_, err = s.db.Exec(
		`INSERT INTO chats (
			account_id, chat_jid, name, is_group, is_channel, last_message,
			last_message_type, last_from_me, last_ts, unread_count
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 0)
		ON CONFLICT(account_id, chat_jid) DO UPDATE SET
			name = CASE WHEN excluded.name != '' AND chats.name = '' THEN excluded.name ELSE chats.name END,
			is_group = CASE WHEN excluded.is_group = 1 THEN 1 ELSE chats.is_group END,
			is_channel = CASE WHEN excluded.is_channel = 1 THEN 1 ELSE chats.is_channel END,
			last_message = CASE WHEN excluded.last_ts >= chats.last_ts THEN excluded.last_message ELSE chats.last_message END,
			last_message_type = CASE WHEN excluded.last_ts >= chats.last_ts THEN excluded.last_message_type ELSE chats.last_message_type END,
			last_from_me = CASE WHEN excluded.last_ts >= chats.last_ts THEN excluded.last_from_me ELSE chats.last_from_me END,
			last_ts = CASE WHEN excluded.last_ts >= chats.last_ts THEN excluded.last_ts ELSE chats.last_ts END`,
		accID, msg.ChatJID, chatName, boolToInt(isGrp), boolToInt(isCh),
		preview, msgType, boolToInt(msg.FromMe), ts,
	)
	return err
}

func (s *MetaStore) SetChatArchived(accountID, chatJID string, archived bool) error {
	if s == nil || s.db == nil || strings.TrimSpace(chatJID) == "" {
		return nil
	}
	accID := normalizeAccountID(accountID)
	isGrp := boolToInt(strings.HasSuffix(chatJID, "@g.us"))
	isCh := boolToInt(strings.HasSuffix(chatJID, "@newsletter"))
	archVal := boolToInt(archived)
	if archived {
		_, err := s.db.Exec(
			`INSERT INTO chats (account_id, chat_jid, is_group, is_channel, archived, pinned, pinned_at)
			 VALUES (?, ?, ?, ?, 1, 0, 0)
			 ON CONFLICT(account_id, chat_jid) DO UPDATE SET archived = 1, pinned = 0, pinned_at = 0`,
			accID, chatJID, isGrp, isCh,
		)
		return err
	}
	_, err := s.db.Exec(
		`INSERT INTO chats (account_id, chat_jid, is_group, is_channel, archived)
		 VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(account_id, chat_jid) DO UPDATE SET archived = excluded.archived`,
		accID, chatJID, isGrp, isCh, archVal,
	)
	return err
}

func (s *MetaStore) SetChatPinned(accountID, chatJID string, pinned bool, pinnedAt int64) error {
	if s == nil || s.db == nil || strings.TrimSpace(chatJID) == "" {
		return nil
	}
	accID := normalizeAccountID(accountID)
	isGrp := boolToInt(strings.HasSuffix(chatJID, "@g.us"))
	isCh := boolToInt(strings.HasSuffix(chatJID, "@newsletter"))
	pinnedAt = normalizeUnixSeconds(pinnedAt)
	if pinned && pinnedAt <= 0 {
		pinnedAt = time.Now().Unix()
	}
	if !pinned {
		pinnedAt = 0
	}
	_, err := s.db.Exec(
		`INSERT INTO chats (account_id, chat_jid, is_group, is_channel, pinned, pinned_at)
		 VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT(account_id, chat_jid) DO UPDATE SET pinned = excluded.pinned, pinned_at = excluded.pinned_at`,
		accID, chatJID, isGrp, isCh, boolToInt(pinned), pinnedAt,
	)
	return err
}

func (s *MetaStore) SetChatMuted(accountID, chatJID string, muteEndTime int64) error {
	if s == nil || s.db == nil || strings.TrimSpace(chatJID) == "" {
		return nil
	}
	accID := normalizeAccountID(accountID)
	isGrp := boolToInt(strings.HasSuffix(chatJID, "@g.us"))
	isCh := boolToInt(strings.HasSuffix(chatJID, "@newsletter"))
	_, err := s.db.Exec(
		`INSERT INTO chats (account_id, chat_jid, is_group, is_channel, mute_end_time)
		 VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(account_id, chat_jid) DO UPDATE SET mute_end_time = excluded.mute_end_time`,
		accID, chatJID, isGrp, isCh, muteEndTime,
	)
	return err
}

func (s *MetaStore) SetChatReadState(accountID, chatJID string, read bool) error {
	if s == nil || s.db == nil || strings.TrimSpace(chatJID) == "" {
		return nil
	}
	accID := normalizeAccountID(accountID)
	if read {
		return s.MarkChatRead(accID, chatJID)
	}
	isGrp := boolToInt(strings.HasSuffix(chatJID, "@g.us"))
	isCh := boolToInt(strings.HasSuffix(chatJID, "@newsletter"))
	_, err := s.db.Exec(
		`INSERT INTO chats (account_id, chat_jid, is_group, is_channel, marked_unread)
		 VALUES (?, ?, ?, ?, 1)
		 ON CONFLICT(account_id, chat_jid) DO UPDATE SET marked_unread = 1`,
		accID, chatJID, isGrp, isCh,
	)
	return err
}

func (s *MetaStore) SetChatAIExcluded(accountID, chatJID string, excluded bool) error {
	if s == nil || s.db == nil || strings.TrimSpace(chatJID) == "" {
		return nil
	}
	accID := normalizeAccountID(accountID)
	jid := strings.TrimSpace(chatJID)
	isGrp := boolToInt(strings.HasSuffix(jid, "@g.us"))
	isCh := boolToInt(strings.HasSuffix(jid, "@newsletter"))
	_, err := s.db.Exec(
		`INSERT INTO chats (account_id, chat_jid, is_group, is_channel, ai_excluded)
		 VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(account_id, chat_jid) DO UPDATE SET ai_excluded = excluded.ai_excluded`,
		accID, jid, isGrp, isCh, boolToInt(excluded),
	)
	return err
}

func (s *MetaStore) DeleteChat(accountID, chatJID string) error {
	if s == nil || s.db == nil || strings.TrimSpace(chatJID) == "" {
		return nil
	}
	accID := normalizeAccountID(accountID)
	jid := strings.TrimSpace(chatJID)
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	for _, q := range []string{
		`DELETE FROM messages WHERE account_id = ? AND chat_jid = ?`,
		`DELETE FROM chat_list_members WHERE account_id = ? AND chat_jid = ?`,
		`DELETE FROM chats WHERE account_id = ? AND chat_jid = ?`,
	} {
		if _, err := tx.Exec(q, accID, jid); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

func (s *MetaStore) UpdateChatName(accountID, chatJID, name string, createIfMissing bool) error {
	cleanName := strings.TrimSpace(name)
	if s == nil || s.db == nil || strings.TrimSpace(chatJID) == "" || cleanName == "" {
		return nil
	}
	accID := normalizeAccountID(accountID)
	if !createIfMissing {
		_, err := s.db.Exec(
			`UPDATE chats SET name = ? WHERE account_id = ? AND chat_jid = ?`,
			cleanName, accID, chatJID,
		)
		return err
	}
	isGrp := boolToInt(strings.HasSuffix(chatJID, "@g.us"))
	isCh := boolToInt(strings.HasSuffix(chatJID, "@newsletter"))
	_, err := s.db.Exec(
		`INSERT INTO chats (account_id, chat_jid, name, is_group, is_channel)
		 VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(account_id, chat_jid) DO UPDATE SET
			name = CASE WHEN excluded.name != '' THEN excluded.name ELSE chats.name END`,
		accID, chatJID, cleanName, isGrp, isCh,
	)
	return err
}

func (s *MetaStore) UpsertChatList(list StoredChatList) error {
	if s == nil || s.db == nil || strings.TrimSpace(list.ListID) == "" {
		return nil
	}
	accID := normalizeAccountID(list.AccountID)
	lType := strings.TrimSpace(list.ListType)
	if lType == "" {
		lType = "CUSTOM"
	}
	_, err := s.db.Exec(
		`INSERT INTO chat_lists (account_id, list_id, name, list_type, color, order_index, is_active, deleted)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(account_id, list_id) DO UPDATE SET
			name = CASE WHEN excluded.name != '' THEN excluded.name ELSE chat_lists.name END,
			list_type = excluded.list_type,
			color = excluded.color,
			order_index = excluded.order_index,
			is_active = excluded.is_active,
			deleted = excluded.deleted`,
		accID, strings.TrimSpace(list.ListID), strings.TrimSpace(list.Name),
		lType, list.Color, list.OrderIndex, boolToInt(list.IsActive), boolToInt(list.Deleted),
	)
	if err != nil {
		return err
	}
	if list.Deleted {
		_, _ = s.db.Exec(`DELETE FROM chat_list_members WHERE account_id = ? AND list_id = ?`, accID, list.ListID)
	}
	return nil
}

func (s *MetaStore) SetChatListMember(accountID, listID, chatJID string, labeled bool) error {
	if s == nil || s.db == nil || strings.TrimSpace(listID) == "" || strings.TrimSpace(chatJID) == "" {
		return nil
	}
	accID := normalizeAccountID(accountID)
	cleanJID := strings.TrimSpace(chatJID)
	cleanLID := strings.TrimSpace(listID)
	if labeled {
		isGrp := boolToInt(strings.HasSuffix(cleanJID, "@g.us"))
		isCh := boolToInt(strings.HasSuffix(cleanJID, "@newsletter"))
		if _, err := s.db.Exec(
			`INSERT OR IGNORE INTO chats (account_id, chat_jid, is_group, is_channel) VALUES (?, ?, ?, ?)`,
			accID, cleanJID, isGrp, isCh,
		); err != nil {
			return err
		}
		_, err := s.db.Exec(
			`INSERT OR IGNORE INTO chat_list_members (account_id, list_id, chat_jid) VALUES (?, ?, ?)`,
			accID, cleanLID, cleanJID,
		)
		return err
	}
	_, err := s.db.Exec(
		`DELETE FROM chat_list_members WHERE account_id = ? AND list_id = ? AND chat_jid = ?`,
		accID, cleanLID, cleanJID,
	)
	return err
}

func (s *MetaStore) ReplaceChatListMembers(accountID, listID string, chatJIDs []string) error {
	if s == nil || s.db == nil || strings.TrimSpace(listID) == "" {
		return nil
	}
	accID := normalizeAccountID(accountID)
	lid := strings.TrimSpace(listID)
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM chat_list_members WHERE account_id = ? AND list_id = ?`, accID, lid); err != nil {
		_ = tx.Rollback()
		return err
	}
	for _, rawJID := range chatJIDs {
		clean := strings.TrimSpace(rawJID)
		if clean == "" {
			continue
		}
		isGrp := boolToInt(strings.HasSuffix(clean, "@g.us"))
		isCh := boolToInt(strings.HasSuffix(clean, "@newsletter"))
		if _, err := tx.Exec(
			`INSERT OR IGNORE INTO chats (account_id, chat_jid, is_group, is_channel) VALUES (?, ?, ?, ?)`,
			accID, clean, isGrp, isCh,
		); err != nil {
			_ = tx.Rollback()
			return err
		}
		if _, err := tx.Exec(
			`INSERT OR IGNORE INTO chat_list_members (account_id, list_id, chat_jid) VALUES (?, ?, ?)`,
			accID, lid, clean,
		); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

func (s *MetaStore) ListLIDChatJIDs(accountID string) ([]string, error) {
	if s == nil || s.db == nil {
		return []string{}, nil
	}
	accID := normalizeAccountID(accountID)
	rows, err := s.db.Query(
		`SELECT chat_jid FROM (
			SELECT chat_jid FROM chats WHERE account_id = ? AND (chat_jid LIKE '%@lid' OR chat_jid LIKE '%@hosted.lid')
			UNION
			SELECT chat_jid FROM chat_list_members WHERE account_id = ? AND (chat_jid LIKE '%@lid' OR chat_jid LIKE '%@hosted.lid')
		)`,
		accID, accID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var jid string
		if rows.Scan(&jid) == nil && strings.TrimSpace(jid) != "" {
			out = append(out, strings.TrimSpace(jid))
		}
	}
	return out, nil
}

func (s *MetaStore) MergeChatJID(accountID, oldJID, newJID string) error {
	if s == nil || s.db == nil {
		return nil
	}
	oldClean := strings.TrimSpace(oldJID)
	newClean := strings.TrimSpace(newJID)
	if oldClean == "" || newClean == "" || oldClean == newClean {
		return nil
	}
	accID := normalizeAccountID(accountID)
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}

	// Copy list memberships to canonical JID and delete old @lid memberships
	if _, err := tx.Exec(
		`INSERT OR IGNORE INTO chat_list_members (account_id, list_id, chat_jid)
		 SELECT account_id, list_id, ? FROM chat_list_members WHERE account_id = ? AND chat_jid = ?`,
		newClean, accID, oldClean,
	); err != nil {
		_ = tx.Rollback()
		return err
	}
	if _, err := tx.Exec(`DELETE FROM chat_list_members WHERE account_id = ? AND chat_jid = ?`, accID, oldClean); err != nil {
		_ = tx.Rollback()
		return err
	}

	// Migrate messages cleanly while avoiding unique constraint collisions
	if _, err := tx.Exec(`UPDATE OR IGNORE messages SET chat_jid = ? WHERE account_id = ? AND chat_jid = ?`, newClean, accID, oldClean); err != nil {
		_ = tx.Rollback()
		return err
	}
	if _, err := tx.Exec(`DELETE FROM messages WHERE account_id = ? AND chat_jid = ?`, accID, oldClean); err != nil {
		_ = tx.Rollback()
		return err
	}

	var name, lastMsg, lastType string
	var isGrp, isCh, fromMe, unread, arch, pin, mUnread, aiExcl int
	var lastTS, pinAt, muteEnd int64
	scanErr := tx.QueryRow(
		`SELECT name, is_group, is_channel, last_message, last_message_type, last_from_me, last_ts,
		        unread_count, archived, pinned, pinned_at, mute_end_time, marked_unread, COALESCE(ai_excluded, 0)
		 FROM chats WHERE account_id = ? AND chat_jid = ?`,
		accID, oldClean,
	).Scan(&name, &isGrp, &isCh, &lastMsg, &lastType, &fromMe, &lastTS, &unread, &arch, &pin, &pinAt, &muteEnd, &mUnread, &aiExcl)

	if scanErr == nil {
		if _, err := tx.Exec(
			`INSERT INTO chats (account_id, chat_jid, name, is_group, is_channel, last_message, last_message_type, last_from_me, last_ts,
			                    unread_count, archived, pinned, pinned_at, mute_end_time, marked_unread, ai_excluded)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			 ON CONFLICT(account_id, chat_jid) DO UPDATE SET
				name = CASE WHEN chats.name != '' THEN chats.name ELSE excluded.name END,
				last_message = CASE WHEN excluded.last_ts > chats.last_ts THEN excluded.last_message ELSE chats.last_message END,
				last_message_type = CASE WHEN excluded.last_ts > chats.last_ts THEN excluded.last_message_type ELSE chats.last_message_type END,
				last_from_me = CASE WHEN excluded.last_ts > chats.last_ts THEN excluded.last_from_me ELSE chats.last_from_me END,
				last_ts = MAX(chats.last_ts, excluded.last_ts),
				unread_count = CASE
					WHEN (CASE WHEN excluded.last_ts > chats.last_ts THEN excluded.last_from_me ELSE chats.last_from_me END) = 1 THEN 0
					WHEN excluded.last_ts > chats.last_ts THEN excluded.unread_count
					ELSE chats.unread_count
				END,
				archived = CASE WHEN chats.archived = 1 OR excluded.archived = 1 THEN 1 ELSE 0 END,
				pinned = CASE WHEN chats.pinned = 1 OR excluded.pinned = 1 THEN 1 ELSE 0 END,
				pinned_at = MAX(chats.pinned_at, excluded.pinned_at),
				mute_end_time = CASE WHEN chats.mute_end_time != 0 THEN chats.mute_end_time ELSE excluded.mute_end_time END,
				marked_unread = CASE WHEN chats.marked_unread = 1 OR excluded.marked_unread = 1 THEN 1 ELSE 0 END,
				ai_excluded = CASE WHEN chats.ai_excluded = 1 OR excluded.ai_excluded = 1 THEN 1 ELSE 0 END`,
			accID, newClean, name, boolToInt(strings.HasSuffix(newClean, "@g.us")) | isGrp,
			boolToInt(strings.HasSuffix(newClean, "@newsletter")) | isCh,
			lastMsg, lastType, fromMe, lastTS, unread, arch, pin, pinAt, muteEnd, mUnread, aiExcl,
		); err != nil {
			_ = tx.Rollback()
			return err
		}
		if _, err := tx.Exec(`DELETE FROM chats WHERE account_id = ? AND chat_jid = ?`, accID, oldClean); err != nil {
			_ = tx.Rollback()
			return err
		}
	} else if scanErr != sql.ErrNoRows {
		_ = tx.Rollback()
		return scanErr
	} else {
		// Ensure canonical chat row exists when migrating a list member with no old chats row
		if _, err := tx.Exec(
			`INSERT OR IGNORE INTO chats (account_id, chat_jid, is_group, is_channel) VALUES (?, ?, ?, ?)`,
			accID, newClean, boolToInt(strings.HasSuffix(newClean, "@g.us")), boolToInt(strings.HasSuffix(newClean, "@newsletter")),
		); err != nil {
			_ = tx.Rollback()
			return err
		}
	}

	return tx.Commit()
}

func (s *MetaStore) UpdateChatListOrder(accountID string, sortedLabelIDs []int32) error {
	if s == nil || s.db == nil || len(sortedLabelIDs) == 0 {
		return nil
	}
	accID := normalizeAccountID(accountID)
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	for idx, lid := range sortedLabelIDs {
		if _, err := tx.Exec(
			`UPDATE chat_lists SET order_index = ? WHERE account_id = ? AND list_id = ?`,
			int32(idx), accID, fmt.Sprintf("%d", lid),
		); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

func (s *MetaStore) HasChatLists(accountID string) bool {
	if s == nil || s.db == nil {
		return false
	}
	accID := normalizeAccountID(accountID)
	var cnt int
	if err := s.db.QueryRow(`SELECT COUNT(1) FROM chat_lists WHERE account_id = ?`, accID).Scan(&cnt); err != nil {
		return false
	}
	return cnt > 0
}

func (s *MetaStore) ListChatLists(accountID string) ([]StoredChatList, error) {
	if s == nil || s.db == nil {
		return []StoredChatList{}, nil
	}
	accID := normalizeAccountID(accountID)
	rows, err := s.db.Query(
		`SELECT cl.account_id, cl.list_id, cl.name, cl.list_type, cl.color, cl.order_index, cl.is_active,
		        COALESCE((
		            SELECT COUNT(1)
		            FROM chat_list_members clm
		            WHERE clm.account_id = cl.account_id AND clm.list_id = cl.list_id
		        ), 0) AS cnt
		 FROM chat_lists cl
		 WHERE cl.account_id = ? AND cl.deleted = 0 AND cl.is_active = 1
		 ORDER BY cl.order_index ASC, cl.name ASC`,
		accID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []StoredChatList
	for rows.Next() {
		var l StoredChatList
		var active int
		if err := rows.Scan(&l.AccountID, &l.ListID, &l.Name, &l.ListType, &l.Color, &l.OrderIndex, &active, &l.Count); err == nil {
			l.IsActive = active == 1
			out = append(out, l)
		}
	}
	if out == nil {
		out = []StoredChatList{}
	}
	return out, nil
}

func (s *MetaStore) CountArchivedChats(accountID string) int {
	if s == nil || s.db == nil {
		return 0
	}
	accID := normalizeAccountID(accountID)
	var count int
	if err := s.db.QueryRow(
		`SELECT COUNT(1) FROM chats WHERE account_id = ? AND archived = 1`,
		accID,
	).Scan(&count); err != nil {
		return 0
	}
	return count
}

func (s *MetaStore) ListChats(accountID string, limit int) ([]StoredChat, error) {
	if s == nil || s.db == nil {
		return []StoredChat{}, nil
	}
	accID := normalizeAccountID(accountID)
	if limit <= 0 || limit > 2000 {
		limit = 500
	}
	rows, err := s.db.Query(
		`SELECT account_id, chat_jid, name, is_group, is_channel, last_message,
		        last_message_type, last_from_me, last_ts, unread_count,
		        archived, pinned, pinned_at, mute_end_time, marked_unread, COALESCE(ai_excluded, 0)
		 FROM chats
		 WHERE account_id = ?
		   AND (
		     last_ts > 0
		     OR last_message != ''
		     OR pinned = 1
		     OR archived = 1
		     OR unread_count > 0
		     OR marked_unread = 1
		     OR COALESCE(ai_excluded, 0) = 1
		     OR is_group = 1
		     OR is_channel = 1
		     OR EXISTS (SELECT 1 FROM chat_list_members clm WHERE clm.account_id = ? AND clm.chat_jid = chats.chat_jid)
		   )
		 ORDER BY pinned DESC, last_ts DESC, pinned_at DESC, LOWER(name) ASC
		 LIMIT ?`,
		accID, accID, limit,
	)
	if err != nil {
		return nil, err
	}
	var out []StoredChat
	seen := make(map[string]bool)
	scanChatRow := func(r *sql.Rows) (StoredChat, bool) {
		var c StoredChat
		var isGrp, isCh, fromMe, arch, pin, mUnread, aiExcl int
		if err := r.Scan(
			&c.AccountID, &c.ChatJID, &c.Name, &isGrp, &isCh, &c.LastMessage,
			&c.LastMessageType, &fromMe, &c.LastTS, &c.UnreadCount,
			&arch, &pin, &c.PinnedAt, &c.MuteEndTime, &mUnread, &aiExcl,
		); err != nil {
			return c, false
		}
		c.IsGroup = isGrp == 1
		c.IsChannel = isCh == 1
		c.LastFromMe = fromMe == 1
		c.Archived = arch == 1
		c.Pinned = pin == 1
		c.MarkedUnread = mUnread == 1
		c.AIExcluded = aiExcl == 1
		return c, true
	}
	for rows.Next() {
		if c, ok := scanChatRow(rows); ok {
			seen[c.ChatJID] = true
			out = append(out, c)
		}
	}
	_ = rows.Close()

	// Ensure all active WhatsApp list members are included even when beyond limit
	listRows, lErr := s.db.Query(
		`SELECT account_id, chat_jid, name, is_group, is_channel, last_message,
		        last_message_type, last_from_me, last_ts, unread_count,
		        archived, pinned, pinned_at, mute_end_time, marked_unread, COALESCE(ai_excluded, 0)
		 FROM chats
		 WHERE account_id = ?
		   AND EXISTS (
		     SELECT 1 FROM chat_list_members clm
		     JOIN chat_lists cl ON cl.account_id = clm.account_id AND cl.list_id = clm.list_id
		     WHERE clm.account_id = ? AND clm.chat_jid = chats.chat_jid AND cl.deleted = 0 AND cl.is_active = 1
		   )`,
		accID, accID,
	)
	if lErr == nil {
		for listRows.Next() {
			if c, ok := scanChatRow(listRows); ok && !seen[c.ChatJID] {
				seen[c.ChatJID] = true
				out = append(out, c)
			}
		}
		_ = listRows.Close()
	}

	memberRows, mErr := s.db.Query(
		`SELECT clm.chat_jid, clm.list_id
		 FROM chat_list_members clm
		 JOIN chat_lists cl ON cl.account_id = clm.account_id AND cl.list_id = clm.list_id
		 WHERE clm.account_id = ? AND cl.deleted = 0 AND cl.is_active = 1`,
		accID,
	)
	listMap := make(map[string][]string)
	if mErr == nil {
		for memberRows.Next() {
			var jid, lid string
			if memberRows.Scan(&jid, &lid) == nil {
				listMap[jid] = append(listMap[jid], lid)
			}
		}
		_ = memberRows.Close()
	}

	for i := range out {
		if lids := listMap[out[i].ChatJID]; len(lids) > 0 {
			out[i].ListIDs = lids
		}
	}
	if out == nil {
		out = []StoredChat{}
	}
	return out, nil
}

func (s *MetaStore) ListChatMessages(accountID, chatJID string, limit int, beforeTS int64) ([]StoredChatMessage, error) {
	if s == nil || s.db == nil || strings.TrimSpace(chatJID) == "" {
		return []StoredChatMessage{}, nil
	}
	accID := strings.TrimSpace(accountID)
	if accID == "" {
		accID = defaultAccountID
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}

	var (
		rows *sql.Rows
		err  error
	)
	if beforeTS > 0 {
		rows, err = s.db.Query(
			`SELECT id, account_id, message_id, chat_jid, sender, sender_name, body, msg_type,
			        from_me, timestamp, has_media, media_path, media_filename, media_mimetype,
			        COALESCE(media_meta_json, ''), COALESCE(transcript, ''), reply_to_id, reactions_json
			 FROM messages WHERE account_id = ? AND chat_jid = ? AND timestamp < ?
			 ORDER BY timestamp DESC, id DESC LIMIT ?`,
			accID, chatJID, beforeTS, limit,
		)
	} else {
		rows, err = s.db.Query(
			`SELECT id, account_id, message_id, chat_jid, sender, sender_name, body, msg_type,
			        from_me, timestamp, has_media, media_path, media_filename, media_mimetype,
			        COALESCE(media_meta_json, ''), COALESCE(transcript, ''), reply_to_id, reactions_json
			 FROM messages WHERE account_id = ? AND chat_jid = ?
			 ORDER BY timestamp DESC, id DESC LIMIT ?`,
			accID, chatJID, limit,
		)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var rev []StoredChatMessage
	for rows.Next() {
		var m StoredChatMessage
		var fromMe, hasMedia int
		var metaJSON, reactRaw string
		if err := rows.Scan(
			&m.ID, &m.AccountID, &m.MessageID, &m.ChatJID, &m.Sender, &m.SenderName,
			&m.Body, &m.MsgType, &fromMe, &m.Timestamp, &hasMedia, &m.MediaPath,
			&m.MediaFilename, &m.MediaMimetype, &metaJSON, &m.Transcript, &m.ReplyToID, &reactRaw,
		); err == nil {
			m.FromMe = fromMe == 1
			m.HasMedia = hasMedia == 1
			m.MediaAvailable = strings.TrimSpace(m.MediaPath) != "" || strings.TrimSpace(metaJSON) != ""
			if reactRaw != "" && reactRaw != "{}" {
				var rmap map[string]string
				if json.Unmarshal([]byte(reactRaw), &rmap) == nil && len(rmap) > 0 {
					m.Reactions = rmap
				}
			}
			rev = append(rev, m)
		}
	}
	// Reverse to chronological ascending order (oldest -> newest)
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	if rev == nil {
		rev = []StoredChatMessage{}
	}
	return rev, nil
}

func (s *MetaStore) UpdateMessageMediaPath(accountID, messageID, mediaPath, filename, mimeType string) error {
	if s == nil || s.db == nil || strings.TrimSpace(messageID) == "" || strings.TrimSpace(mediaPath) == "" {
		return nil
	}
	accID := normalizeAccountID(accountID)
	_, err := s.db.Exec(
		`UPDATE messages
		 SET media_path = ?,
		     media_filename = CASE WHEN ? != '' THEN ? ELSE media_filename END,
		     media_mimetype = CASE WHEN ? != '' THEN ? ELSE media_mimetype END
		 WHERE account_id = ? AND message_id = ?`,
		mediaPath, filename, filename, mimeType, mimeType, accID, messageID,
	)
	return err
}

func (s *MetaStore) GetMessageMediaFull(accountID, messageID string) (string, string, string, string, error) {
	if s == nil || s.db == nil || strings.TrimSpace(messageID) == "" {
		return "", "", "", "", sql.ErrNoRows
	}
	accID := normalizeAccountID(accountID)
	var p, fname, mtype, metaJSON string
	err := s.db.QueryRow(
		`SELECT media_path, media_filename, media_mimetype, COALESCE(media_meta_json, '')
		 FROM messages WHERE account_id = ? AND message_id = ?`,
		accID, messageID,
	).Scan(&p, &fname, &mtype, &metaJSON)
	return p, fname, mtype, metaJSON, err
}

func (s *MetaStore) GetMessageMedia(accountID, messageID string) (string, string, string, error) {
	p, fname, mtype, _, err := s.GetMessageMediaFull(accountID, messageID)
	return p, fname, mtype, err
}

func (s *MetaStore) GetMessageTranscript(accountID, messageID string) (string, error) {
	if s == nil || s.db == nil || strings.TrimSpace(messageID) == "" {
		return "", sql.ErrNoRows
	}
	accID := normalizeAccountID(accountID)
	var tr string
	err := s.db.QueryRow(
		`SELECT COALESCE(transcript, '') FROM messages WHERE account_id = ? AND message_id = ?`,
		accID, strings.TrimSpace(messageID),
	).Scan(&tr)
	return tr, err
}

func (s *MetaStore) SetMessageTranscript(accountID, messageID, transcript string) error {
	if s == nil || s.db == nil || strings.TrimSpace(messageID) == "" {
		return nil
	}
	accID := normalizeAccountID(accountID)
	_, err := s.db.Exec(
		`UPDATE messages SET transcript = ? WHERE account_id = ? AND message_id = ?`,
		strings.TrimSpace(transcript), accID, strings.TrimSpace(messageID),
	)
	return err
}

type RecentMessageItem struct {
	ID              int64             `json:"id"`
	AccountID       string            `json:"account_id"`
	MessageID       string            `json:"message_id"`
	ChatJID         string            `json:"chat_jid"`
	ChatName        string            `json:"chat_name"`
	IsGroup         bool              `json:"is_group"`
	IsChannel       bool              `json:"is_channel"`
	ChatUnreadCount int               `json:"chat_unread_count"`
	ChatArchived    bool              `json:"chat_archived"`
	ChatMuted       bool              `json:"chat_muted"`
	ChatAIExcluded  bool              `json:"chat_ai_excluded"`
	ListIDs         []string          `json:"list_ids,omitempty"`
	Sender          string            `json:"sender"`
	SenderName      string            `json:"sender_name"`
	Body            string            `json:"body"`
	MsgType         string            `json:"msg_type"`
	FromMe          bool              `json:"from_me"`
	Timestamp       int64             `json:"timestamp"`
	HasMedia        bool              `json:"has_media"`
	MediaAvailable  bool              `json:"media_available"`
	MediaFilename   string            `json:"media_filename,omitempty"`
	MediaMimetype   string            `json:"media_mimetype,omitempty"`
	Transcript      string            `json:"transcript,omitempty"`
	ReplyToID       string            `json:"reply_to_id,omitempty"`
	Reactions       map[string]string `json:"reactions,omitempty"`
}

type RecentMessagesFilter struct {
	SinceHours        float64
	UnreadOnly        bool
	ListName          string
	ExcludeArchived   bool
	ExcludeMuted      bool
	ExcludeAIExcluded bool
	ExcludedChatJIDs  []string
	Query             string
	Limit             int
	IncludeOwn        bool
}

func (s *MetaStore) ListRecentMessages(accountID string, f RecentMessagesFilter) ([]RecentMessageItem, error) {
	if s == nil || s.db == nil {
		return []RecentMessageItem{}, nil
	}
	accID := normalizeAccountID(accountID)
	limit := f.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	nowSec := time.Now().Unix()

	clauses := []string{"m.account_id = ?"}
	args := []interface{}{accID}

	if f.SinceHours > 0 {
		cutoff := nowSec - int64(f.SinceHours*3600)
		clauses = append(clauses, "m.timestamp >= ?")
		args = append(args, cutoff)
	}
	if !f.IncludeOwn {
		clauses = append(clauses, "m.from_me = 0")
	}
	if f.UnreadOnly {
		clauses = append(clauses, "(c.unread_count > 0 OR c.marked_unread = 1)")
	}
	if f.ExcludeArchived {
		clauses = append(clauses, "c.archived = 0")
	}
	if f.ExcludeMuted {
		clauses = append(clauses, "(c.mute_end_time = 0 OR (c.mute_end_time > 0 AND c.mute_end_time <= ?))")
		args = append(args, nowSec)
	}
	if f.ExcludeAIExcluded {
		clauses = append(clauses, "COALESCE(c.ai_excluded, 0) = 0")
	}
	if ln := strings.TrimSpace(f.ListName); ln != "" {
		clauses = append(clauses, `EXISTS (
			SELECT 1 FROM chat_list_members clm
			JOIN chat_lists cl ON cl.account_id = clm.account_id AND cl.list_id = clm.list_id
			WHERE clm.account_id = m.account_id
			  AND clm.chat_jid = m.chat_jid
			  AND cl.deleted = 0 AND cl.is_active = 1
			  AND (LOWER(TRIM(cl.name)) = LOWER(?) OR cl.list_id = ?)
		)`)
		args = append(args, ln, ln)
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		like := "%" + strings.ToLower(q) + "%"
		clauses = append(clauses, "(LOWER(m.body) LIKE ? OR LOWER(COALESCE(m.transcript, '')) LIKE ? OR LOWER(m.sender_name) LIKE ? OR LOWER(c.name) LIKE ? OR LOWER(m.chat_jid) LIKE ?)")
		args = append(args, like, like, like, like, like)
	}

	excludedSet := make(map[string]bool, len(f.ExcludedChatJIDs))
	for _, raw := range f.ExcludedChatJIDs {
		if j := strings.TrimSpace(raw); j != "" {
			excludedSet[strings.ToLower(j)] = true
		}
	}

	queryLimit := limit
	if len(excludedSet) > 0 {
		queryLimit = limit + len(excludedSet)*10
		if queryLimit > 500 {
			queryLimit = 500
		}
	}

	sqlStr := `SELECT m.id, m.account_id, m.message_id, m.chat_jid, COALESCE(c.name, ''),
	                  COALESCE(c.is_group, 0), COALESCE(c.is_channel, 0),
	                  COALESCE(c.unread_count, 0), COALESCE(c.archived, 0),
	                  COALESCE(c.mute_end_time, 0), COALESCE(c.ai_excluded, 0),
	                  m.sender, m.sender_name, m.body, m.msg_type, m.from_me, m.timestamp,
	                  m.has_media, m.media_path, m.media_filename, m.media_mimetype,
	                  COALESCE(m.media_meta_json, ''), COALESCE(m.transcript, ''), m.reply_to_id, m.reactions_json
	           FROM messages m
	           JOIN chats c ON c.account_id = m.account_id AND c.chat_jid = m.chat_jid
	           WHERE ` + strings.Join(clauses, " AND ") + `
	           ORDER BY m.timestamp DESC, m.id DESC
	           LIMIT ?`
	args = append(args, queryLimit)

	rows, err := s.db.Query(sqlStr, args...)
	if err != nil {
		return nil, err
	}

	out := make([]RecentMessageItem, 0)
	for rows.Next() {
		var it RecentMessageItem
		var isGrp, isCh, arch, aiExcl, fromMe, hasMedia int
		var muteEnd int64
		var mediaPath, metaJSON, reactRaw string
		if err := rows.Scan(
			&it.ID, &it.AccountID, &it.MessageID, &it.ChatJID, &it.ChatName,
			&isGrp, &isCh, &it.ChatUnreadCount, &arch, &muteEnd, &aiExcl,
			&it.Sender, &it.SenderName, &it.Body, &it.MsgType, &fromMe, &it.Timestamp,
			&hasMedia, &mediaPath, &it.MediaFilename, &it.MediaMimetype,
			&metaJSON, &it.Transcript, &it.ReplyToID, &reactRaw,
		); err != nil {
			continue
		}
		if excludedSet[strings.ToLower(it.ChatJID)] {
			continue
		}
		it.IsGroup = isGrp == 1
		it.IsChannel = isCh == 1
		it.ChatArchived = arch == 1
		it.ChatMuted = muteEnd < 0 || muteEnd > nowSec
		it.ChatAIExcluded = aiExcl == 1
		it.FromMe = fromMe == 1
		it.HasMedia = hasMedia == 1
		it.MediaAvailable = strings.TrimSpace(mediaPath) != "" || strings.TrimSpace(metaJSON) != ""
		if reactRaw != "" && reactRaw != "{}" {
			var rmap map[string]string
			if json.Unmarshal([]byte(reactRaw), &rmap) == nil && len(rmap) > 0 {
				it.Reactions = rmap
			}
		}
		out = append(out, it)
		if len(out) >= limit {
			break
		}
	}
	_ = rows.Close()

	memberRows, mErr := s.db.Query(
		`SELECT clm.chat_jid, clm.list_id
		 FROM chat_list_members clm
		 JOIN chat_lists cl ON cl.account_id = clm.account_id AND cl.list_id = clm.list_id
		 WHERE clm.account_id = ? AND cl.deleted = 0 AND cl.is_active = 1`,
		accID,
	)
	listMap := make(map[string][]string)
	if mErr == nil {
		for memberRows.Next() {
			var jid, lid string
			if memberRows.Scan(&jid, &lid) == nil {
				listMap[jid] = append(listMap[jid], lid)
			}
		}
		_ = memberRows.Close()
	}

	for i := range out {
		if lids := listMap[out[i].ChatJID]; len(lids) > 0 {
			out[i].ListIDs = lids
		}
	}
	return out, nil
}

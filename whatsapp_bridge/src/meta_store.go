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
	AccountID       string `json:"account_id"`
	ChatJID         string `json:"chat_jid"`
	Name            string `json:"name"`
	IsGroup         bool   `json:"is_group"`
	IsChannel       bool   `json:"is_channel"`
	LastMessage     string `json:"last_message"`
	LastMessageType string `json:"last_message_type"`
	LastFromMe      bool   `json:"last_from_me"`
	LastTS          int64  `json:"last_ts"`
	UnreadCount     int    `json:"unread_count"`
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
	HasMedia      bool              `json:"has_media"`
	MediaPath     string            `json:"-"`
	MediaFilename string            `json:"media_filename,omitempty"`
	MediaMimetype string            `json:"media_mimetype,omitempty"`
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
		PRIMARY KEY (account_id, chat_jid)
	);
	CREATE INDEX IF NOT EXISTS idx_chats_account_ts ON chats(account_id, last_ts DESC);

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
		reply_to_id TEXT NOT NULL DEFAULT '',
		reactions_json TEXT NOT NULL DEFAULT '{}',
		UNIQUE(account_id, message_id)
	);
	CREATE INDEX IF NOT EXISTS idx_messages_chat_ts ON messages(account_id, chat_jid, timestamp DESC, id DESC);
	`
	if _, err := db.Exec(schema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("init meta schema: %w", err)
	}

	return &MetaStore{db: db}, nil
}

func (s *MetaStore) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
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

func (s *MetaStore) UpsertChatMessage(msg StoredChatMessage) error {
	if s == nil || s.db == nil || strings.TrimSpace(msg.MessageID) == "" || strings.TrimSpace(msg.ChatJID) == "" {
		return nil
	}
	accID := strings.TrimSpace(msg.AccountID)
	if accID == "" {
		accID = defaultAccountID
	}
	ts := msg.Timestamp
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
			reply_to_id, reactions_json
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(account_id, message_id) DO UPDATE SET
			body = CASE WHEN excluded.body != '' THEN excluded.body ELSE messages.body END,
			media_path = CASE WHEN excluded.media_path != '' THEN excluded.media_path ELSE messages.media_path END,
			media_filename = CASE WHEN excluded.media_filename != '' THEN excluded.media_filename ELSE messages.media_filename END,
			media_mimetype = CASE WHEN excluded.media_mimetype != '' THEN excluded.media_mimetype ELSE messages.media_mimetype END`,
		accID, msg.MessageID, msg.ChatJID, msg.Sender, msg.SenderName, msg.Body, msgType,
		boolToInt(msg.FromMe), ts, boolToInt(msg.HasMedia), msg.MediaPath, msg.MediaFilename,
		msg.MediaMimetype, msg.ReplyToID, reactRaw,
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
	if msg.FromMe {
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
			unread_count = chats.unread_count + excluded.unread_count`,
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
		`UPDATE chats SET unread_count = 0 WHERE account_id = ? AND chat_jid = ?`,
		accID, chatJID,
	)
	return err
}

func (s *MetaStore) ListChats(accountID string, limit int) ([]StoredChat, error) {
	if s == nil || s.db == nil {
		return []StoredChat{}, nil
	}
	accID := strings.TrimSpace(accountID)
	if accID == "" {
		accID = defaultAccountID
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.Query(
		`SELECT account_id, chat_jid, name, is_group, is_channel, last_message,
		        last_message_type, last_from_me, last_ts, unread_count
		 FROM chats WHERE account_id = ? ORDER BY last_ts DESC LIMIT ?`,
		accID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []StoredChat
	for rows.Next() {
		var c StoredChat
		var isGrp, isCh, fromMe int
		if err := rows.Scan(
			&c.AccountID, &c.ChatJID, &c.Name, &isGrp, &isCh, &c.LastMessage,
			&c.LastMessageType, &fromMe, &c.LastTS, &c.UnreadCount,
		); err == nil {
			c.IsGroup = isGrp == 1
			c.IsChannel = isCh == 1
			c.LastFromMe = fromMe == 1
			out = append(out, c)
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
			        reply_to_id, reactions_json
			 FROM messages WHERE account_id = ? AND chat_jid = ? AND timestamp < ?
			 ORDER BY timestamp DESC, id DESC LIMIT ?`,
			accID, chatJID, beforeTS, limit,
		)
	} else {
		rows, err = s.db.Query(
			`SELECT id, account_id, message_id, chat_jid, sender, sender_name, body, msg_type,
			        from_me, timestamp, has_media, media_path, media_filename, media_mimetype,
			        reply_to_id, reactions_json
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
		var reactRaw string
		if err := rows.Scan(
			&m.ID, &m.AccountID, &m.MessageID, &m.ChatJID, &m.Sender, &m.SenderName,
			&m.Body, &m.MsgType, &fromMe, &m.Timestamp, &hasMedia, &m.MediaPath,
			&m.MediaFilename, &m.MediaMimetype, &m.ReplyToID, &reactRaw,
		); err == nil {
			m.FromMe = fromMe == 1
			m.HasMedia = hasMedia == 1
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

func (s *MetaStore) GetMessageMedia(accountID, messageID string) (string, string, string, error) {
	if s == nil || s.db == nil || strings.TrimSpace(messageID) == "" {
		return "", "", "", sql.ErrNoRows
	}
	accID := strings.TrimSpace(accountID)
	if accID == "" {
		accID = defaultAccountID
	}
	var p, fname, mtype string
	err := s.db.QueryRow(
		`SELECT media_path, media_filename, media_mimetype
		 FROM messages WHERE account_id = ? AND message_id = ?`,
		accID, messageID,
	).Scan(&p, &fname, &mtype)
	return p, fname, mtype, err
}

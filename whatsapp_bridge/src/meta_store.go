package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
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

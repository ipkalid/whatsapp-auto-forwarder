package bridge

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

const (
	StatusPending = "pending"
	StatusSent    = "sent"
	StatusFailed  = "failed"

	SourceSMS      = "sms"
	SourceWhatsApp = "whatsapp"
	SourceTest     = "test"

	maxDedupRows = 10000
	maxOutboxLog = 500
)

// OutboxItem represents a queued message awaiting delivery to the target WhatsApp number.
type OutboxItem struct {
	ID            int64
	Source        string
	Sender        string
	Preview       string
	FormattedBody string
	Status        string
	Attempts      int
	NextAttemptMs int64
	LastError     string
	CreatedAtMs   int64
	UpdatedAtMs   int64
}

// Store persists durable outbox messages, deduplication keys, and metadata in SQLite.
type Store struct {
	db *sql.DB
}

// OpenStore opens or creates the bridge SQLite database.
func OpenStore(dbPath string) (*Store, error) {
	dsn := fmt.Sprintf("file:%s?_journal_mode=WAL&_busy_timeout=5000&_synchronous=NORMAL&_foreign_keys=on", dbPath)
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, fmt.Errorf("open bridge db: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	if err := migrateStore(db); err != nil {
		_ = db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

func migrateStore(db *sql.DB) error {
	schema := `
	CREATE TABLE IF NOT EXISTS meta (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL
	);

	CREATE TABLE IF NOT EXISTS dedup (
		dedup_key TEXT PRIMARY KEY,
		created_at_ms INTEGER NOT NULL
	);

	CREATE TABLE IF NOT EXISTS outbox (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		source TEXT NOT NULL,
		sender TEXT NOT NULL,
		preview TEXT NOT NULL,
		formatted_body TEXT NOT NULL,
		status TEXT NOT NULL,
		attempts INTEGER NOT NULL DEFAULT 0,
		next_attempt_ms INTEGER NOT NULL DEFAULT 0,
		last_error TEXT NOT NULL DEFAULT '',
		created_at_ms INTEGER NOT NULL,
		updated_at_ms INTEGER NOT NULL
	);

	CREATE INDEX IF NOT EXISTS idx_outbox_pending ON outbox(status, next_attempt_ms, id);
	CREATE INDEX IF NOT EXISTS idx_dedup_created ON dedup(created_at_ms);
	`
	if _, err := db.Exec(schema); err != nil {
		return fmt.Errorf("migrate bridge db: %w", err)
	}
	return nil
}

// Close closes the underlying SQLite connection.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// GetMeta reads a key from the meta table. Returns ("", nil) if missing.
func (s *Store) GetMeta(key string) (string, error) {
	var val string
	err := s.db.QueryRow(`SELECT value FROM meta WHERE key = ?`, key).Scan(&val)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return val, err
}

// SetMeta upserts a key/value pair into meta.
func (s *Store) SetMeta(key, value string) error {
	_, err := s.db.Exec(
		`INSERT INTO meta(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		key, value,
	)
	return err
}

// DeleteMeta removes a key from meta.
func (s *Store) DeleteMeta(key string) error {
	_, err := s.db.Exec(`DELETE FROM meta WHERE key = ?`, key)
	return err
}

// EnqueueIfNew atomically deduplicates (when dedupKey != "") and inserts a message into the outbox.
func (s *Store) EnqueueIfNew(dedupKey, source, sender, preview, formattedBody string, nowMs int64) (int64, bool, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, false, err
	}
	defer func() {
		if tx != nil {
			_ = tx.Rollback()
		}
	}()

	if dedupKey != "" {
		res, err := tx.Exec(
			`INSERT OR IGNORE INTO dedup(dedup_key, created_at_ms) VALUES(?, ?)`,
			dedupKey, nowMs,
		)
		if err != nil {
			return 0, false, err
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return 0, false, err
		}
		if affected == 0 {
			if err := tx.Commit(); err != nil {
				return 0, false, err
			}
			tx = nil
			return 0, false, nil
		}
	}

	res, err := tx.Exec(
		`INSERT INTO outbox(source, sender, preview, formatted_body, status, attempts, next_attempt_ms, last_error, created_at_ms, updated_at_ms)
		 VALUES(?, ?, ?, ?, ?, 0, ?, '', ?, ?)`,
		source, sender, preview, formattedBody, StatusPending, nowMs, nowMs, nowMs,
	)
	if err != nil {
		return 0, false, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, false, err
	}

	// Opportunistically keep dedup & historical sent rows bounded.
	_, _ = tx.Exec(`DELETE FROM dedup WHERE dedup_key IN (SELECT dedup_key FROM dedup ORDER BY created_at_ms DESC LIMIT -1 OFFSET ?)`, maxDedupRows)
	_, _ = tx.Exec(`DELETE FROM outbox WHERE status != ? AND id NOT IN (SELECT id FROM outbox ORDER BY id DESC LIMIT ?)`, StatusPending, maxOutboxLog)

	if err := tx.Commit(); err != nil {
		return 0, false, err
	}
	tx = nil
	return id, true, nil
}

// NextDue returns the oldest pending outbox item whose next_attempt_ms <= nowMs.
// Also returns the earliest future next_attempt_ms (or 0 if none).
func (s *Store) NextDue(nowMs int64) (*OutboxItem, int64, error) {
	row := s.db.QueryRow(
		`SELECT id, source, sender, preview, formatted_body, status, attempts, next_attempt_ms, last_error, created_at_ms, updated_at_ms
		 FROM outbox
		 WHERE status = ? AND next_attempt_ms <= ?
		 ORDER BY id ASC
		 LIMIT 1`,
		StatusPending, nowMs,
	)
	var item OutboxItem
	err := row.Scan(
		&item.ID, &item.Source, &item.Sender, &item.Preview, &item.FormattedBody,
		&item.Status, &item.Attempts, &item.NextAttemptMs, &item.LastError,
		&item.CreatedAtMs, &item.UpdatedAtMs,
	)
	if err == nil {
		return &item, 0, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, 0, err
	}

	var nextTs sql.NullInt64
	err = s.db.QueryRow(
		`SELECT MIN(next_attempt_ms) FROM outbox WHERE status = ?`,
		StatusPending,
	).Scan(&nextTs)
	if err != nil {
		return nil, 0, err
	}
	if nextTs.Valid {
		return nil, nextTs.Int64, nil
	}
	return nil, 0, nil
}

// MarkSent marks an outbox item as delivered.
func (s *Store) MarkSent(id int64, nowMs int64) error {
	_, err := s.db.Exec(
		`UPDATE outbox SET status = ?, last_error = '', updated_at_ms = ? WHERE id = ?`,
		StatusSent, nowMs, id,
	)
	return err
}

// MarkAttemptFailed increments attempts and schedules exponential retry, or marks permanently failed after maxAttempts.
func (s *Store) MarkAttemptFailed(id int64, errMsg string, nowMs int64, maxAttempts int) error {
	var attempts int
	err := s.db.QueryRow(`SELECT attempts FROM outbox WHERE id = ?`, id).Scan(&attempts)
	if err != nil {
		return err
	}
	attempts++
	status := StatusPending
	var nextAttemptMs int64
	if attempts >= maxAttempts {
		status = StatusFailed
		nextAttemptMs = nowMs
	} else {
		backoff := RetryBackoff(attempts)
		nextAttemptMs = nowMs + backoff.Milliseconds()
	}

	_, err = s.db.Exec(
		`UPDATE outbox SET status = ?, attempts = ?, next_attempt_ms = ?, last_error = ?, updated_at_ms = ? WHERE id = ?`,
		status, attempts, nextAttemptMs, TruncatePreview(errMsg, 220), nowMs, id,
	)
	return err
}

// RetryBackoff computes capped exponential backoff for outbox retries.
func RetryBackoff(attempt int) time.Duration {
	if attempt <= 1 {
		return 5 * time.Second
	}
	delay := 5 * time.Second
	for i := 1; i < attempt; i++ {
		delay *= 2
		if delay >= 5*time.Minute {
			return 5 * time.Minute
		}
	}
	return delay
}

// RetryFailed resets failed outbox items back to pending for immediate delivery.
func (s *Store) RetryFailed(nowMs int64) (int64, error) {
	res, err := s.db.Exec(
		`UPDATE outbox SET status = ?, attempts = 0, next_attempt_ms = ?, last_error = '', updated_at_ms = ? WHERE status = ?`,
		StatusPending, nowMs, nowMs, StatusFailed,
	)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// Stats returns aggregate counters for the UI.
func (s *Store) Stats() (pending, sentSMS, sentWA, failed int, err error) {
	rows, err := s.db.Query(`SELECT source, status, COUNT(*) FROM outbox GROUP BY source, status`)
	if err != nil {
		return 0, 0, 0, 0, err
	}
	defer rows.Close()

	for rows.Next() {
		var source, status string
		var count int
		if err := rows.Scan(&source, &status, &count); err != nil {
			return 0, 0, 0, 0, err
		}
		switch status {
		case StatusPending:
			pending += count
		case StatusFailed:
			failed += count
		case StatusSent:
			switch source {
			case SourceSMS:
				sentSMS += count
			case SourceWhatsApp:
				sentWA += count
			}
		}
	}
	return pending, sentSMS, sentWA, failed, rows.Err()
}

// RecentLogs returns up to limit most recent outbox records, newest first.
func (s *Store) RecentLogs(limit int) ([]LogEntry, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.Query(
		`SELECT id, source, sender, preview, status, attempts, last_error, created_at_ms, updated_at_ms
		 FROM outbox
		 ORDER BY id DESC
		 LIMIT ?`,
		limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	logs := make([]LogEntry, 0, limit)
	for rows.Next() {
		var e LogEntry
		if err := rows.Scan(
			&e.ID, &e.Source, &e.Sender, &e.Preview, &e.Status,
			&e.Attempts, &e.LastError, &e.CreatedAtMs, &e.UpdatedAtMs,
		); err != nil {
			return nil, err
		}
		logs = append(logs, e)
	}
	return logs, rows.Err()
}

package spark

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"douyin-auto-go/douyin"
	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS spark_targets (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id TEXT NOT NULL UNIQUE,
    enabled INTEGER NOT NULL DEFAULT 1,
    message TEXT NOT NULL,
    interval_nanos INTEGER NOT NULL,
    renew_before_nanos INTEGER NOT NULL,
    conversation_id TEXT NOT NULL DEFAULT '',
    conversation_short_id INTEGER NOT NULL DEFAULT 0,
    is_group INTEGER NOT NULL DEFAULT 0,
    last_message_id TEXT NOT NULL DEFAULT '',
    last_inbound_at INTEGER,
    last_outbound_at INTEGER,
    last_interaction_at INTEGER,
    next_due_at INTEGER,
    retry_count INTEGER NOT NULL DEFAULT 0,
    next_retry_at INTEGER,
    last_error TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS spark_inbound_events (
    message_id TEXT PRIMARY KEY,
    target_id INTEGER NOT NULL REFERENCES spark_targets(id) ON DELETE CASCADE,
    received_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS spark_delivery_attempts (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    target_id INTEGER NOT NULL REFERENCES spark_targets(id) ON DELETE CASCADE,
    scheduled_at INTEGER NOT NULL,
    attempt_no INTEGER NOT NULL,
    status TEXT NOT NULL,
    sent_at INTEGER,
    error TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_spark_targets_due
    ON spark_targets(enabled, next_due_at, next_retry_at);

CREATE INDEX IF NOT EXISTS idx_spark_attempts_target_created
    ON spark_delivery_attempts(target_id, created_at);
`

// Store persists target configuration, interaction state and delivery history.
// It deliberately stores no account credentials or raw message contents.
type Store struct {
	db *sql.DB
}

func OpenStore(path string) (*Store, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, fmt.Errorf("spark database path is required")
	}
	if path != ":memory:" && !strings.HasPrefix(path, "file:") {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, fmt.Errorf("create spark database directory: %w", err)
		}
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open spark database: %w", err)
	}
	// SQLite is embedded and the first version runs one scheduler process. A
	// single connection also keeps in-memory test databases predictable.
	db.SetMaxOpenConns(1)
	store := &Store{db: db}
	if err := store.initialize(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	return store, nil
}

func (s *Store) initialize(ctx context.Context) error {
	pragmas := []string{
		"PRAGMA busy_timeout = 5000",
		"PRAGMA foreign_keys = ON",
		"PRAGMA journal_mode = WAL",
	}
	for _, statement := range pragmas {
		if _, err := s.db.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("configure spark database: %w", err)
		}
	}
	if _, err := s.db.ExecContext(ctx, schema); err != nil {
		return fmt.Errorf("create spark database schema: %w", err)
	}
	return nil
}

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// SyncTargets makes the configured target list authoritative. Targets removed
// from the file are disabled but kept so their history is not lost.
func (s *Store) SyncTargets(ctx context.Context, targets []TargetConfig) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin target sync: %w", err)
	}
	defer tx.Rollback()

	now := time.Now().UTC().UnixNano()
	if _, err := tx.ExecContext(ctx, `UPDATE spark_targets SET enabled = 0, updated_at = ?`, now); err != nil {
		return fmt.Errorf("disable removed spark targets: %w", err)
	}
	const statement = `
INSERT INTO spark_targets (
    user_id, enabled, message, interval_nanos, renew_before_nanos,
    conversation_id, conversation_short_id, is_group, created_at, updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(user_id) DO UPDATE SET
    enabled = excluded.enabled,
    message = excluded.message,
    interval_nanos = excluded.interval_nanos,
    renew_before_nanos = excluded.renew_before_nanos,
    conversation_id = CASE
        WHEN excluded.conversation_id <> '' THEN excluded.conversation_id
        ELSE spark_targets.conversation_id
    END,
    conversation_short_id = CASE
        WHEN excluded.conversation_short_id <> 0 THEN excluded.conversation_short_id
        ELSE spark_targets.conversation_short_id
    END,
    is_group = excluded.is_group,
    updated_at = excluded.updated_at`
	for _, target := range targets {
		if _, err := tx.ExecContext(ctx, statement,
			target.UserID,
			boolInt(target.Enabled),
			target.Message,
			int64(24*time.Hour),
			int64(0),
			target.ConversationID,
			target.ConversationShortID,
			boolInt(target.IsGroup),
			now,
			now,
		); err != nil {
			return fmt.Errorf("sync spark target %s: %w", target.UserID, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit target sync: %w", err)
	}
	return nil
}

// InitializeDue schedules targets that have a conversation but no persisted
// schedule yet. It is intentionally a no-op for targets with an existing
// next_due_at, so restarting the process does not move an already planned
// delivery.
func (s *Store) InitializeDue(ctx context.Context, now time.Time, schedule DailySchedule) error {
	nextDue := schedule.InitialDueAt(now).UnixNano()
	_, err := s.db.ExecContext(ctx, `
UPDATE spark_targets SET
    next_due_at = ?,
    updated_at = ?
WHERE enabled = 1
  AND next_due_at IS NULL
  AND conversation_id <> ''
  AND conversation_short_id <> 0`, nextDue, now.UTC().UnixNano())
	if err != nil {
		return fmt.Errorf("initialize spark schedules: %w", err)
	}
	return nil
}

// ScheduleStartup makes every configured target with a known conversation due
// immediately. It is used only when send_on_start is enabled, so each process
// start can produce one intentional delivery.
func (s *Store) ScheduleStartup(ctx context.Context, now time.Time) error {
	nowNanos := now.UTC().UnixNano()
	_, err := s.db.ExecContext(ctx, `
UPDATE spark_targets SET
    next_due_at = ?,
    next_retry_at = NULL,
    updated_at = ?
WHERE enabled = 1
  AND conversation_id <> ''
  AND conversation_short_id <> 0`, nowNanos, nowNanos)
	if err != nil {
		return fmt.Errorf("schedule startup spark deliveries: %w", err)
	}
	return nil
}

// ScheduleMessageReply makes one configured target immediately due after a
// newly received message. The caller is responsible for deduplicating the
// inbound message before calling this method.
func (s *Store) ScheduleMessageReply(ctx context.Context, userID string, now time.Time) (bool, error) {
	nowNanos := now.UTC().UnixNano()
	result, err := s.db.ExecContext(ctx, `
UPDATE spark_targets SET
    next_due_at = ?,
    next_retry_at = NULL,
    updated_at = ?
WHERE user_id = ?
  AND enabled = 1
  AND conversation_id <> ''
  AND conversation_short_id <> 0`, nowNanos, nowNanos, userID)
	if err != nil {
		return false, fmt.Errorf("schedule message reply for %s: %w", userID, err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("check message reply schedule for %s: %w", userID, err)
	}
	return rows > 0, nil
}

// RecordInbound records a configured target's message and returns false for an
// unconfigured target or a duplicate message ID.
func (s *Store) RecordInbound(ctx context.Context, message douyin.Message) (bool, error) {
	if message.SenderID == 0 {
		return false, nil
	}
	targetUserID := strconv.FormatInt(message.SenderID, 10)
	eventAt := message.Timestamp
	if eventAt.IsZero() {
		eventAt = time.Now().UTC()
	}
	now := time.Now().UTC().UnixNano()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("begin inbound message: %w", err)
	}
	defer tx.Rollback()

	var targetID int64
	var enabled int
	err = tx.QueryRowContext(ctx, `
SELECT id, enabled
FROM spark_targets WHERE user_id = ?`, targetUserID).
		Scan(&targetID, &enabled)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("find inbound spark target: %w", err)
	}
	if enabled == 0 {
		return false, nil
	}

	if message.MessageID != "" {
		result, err := tx.ExecContext(ctx, `
INSERT OR IGNORE INTO spark_inbound_events(message_id, target_id, received_at)
VALUES (?, ?, ?)`, message.MessageID, targetID, now)
		if err != nil {
			return false, fmt.Errorf("record inbound message ID: %w", err)
		}
		rows, err := result.RowsAffected()
		if err != nil {
			return false, fmt.Errorf("check inbound message ID: %w", err)
		}
		if rows == 0 {
			return false, nil
		}
	}

	_, err = tx.ExecContext(ctx, `
UPDATE spark_targets SET
    conversation_id = CASE WHEN ? <> '' THEN ? ELSE conversation_id END,
    conversation_short_id = CASE WHEN ? <> 0 THEN ? ELSE conversation_short_id END,
    last_message_id = ?,
    last_inbound_at = ?,
    last_interaction_at = ?,
    updated_at = ?
WHERE id = ?`,
		message.ConversationID, message.ConversationID,
		message.ConversationShortID, message.ConversationShortID,
		message.MessageID, eventAt.UnixNano(), eventAt.UnixNano(), now, targetID)
	if err != nil {
		return false, fmt.Errorf("update inbound spark state: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit inbound spark state: %w", err)
	}
	return true, nil
}

type DueTarget struct {
	ID                  int64
	UserID              string
	Message             string
	ConversationID      string
	ConversationShortID int64
	IsGroup             bool
	RetryCount          int
	NextDueAt           time.Time
}

func (s *Store) ListDue(ctx context.Context, now time.Time, limit int) ([]DueTarget, error) {
	if limit <= 0 {
		limit = 100
	}
	nowNanos := now.UnixNano()
	rows, err := s.db.QueryContext(ctx, `
SELECT id, user_id, message, conversation_id, conversation_short_id,
       is_group, retry_count, next_due_at
FROM spark_targets
WHERE enabled = 1
  AND next_due_at IS NOT NULL
  AND next_due_at <= ?
  AND (next_retry_at IS NULL OR next_retry_at <= ?)
  AND conversation_id <> ''
  AND conversation_short_id <> 0
ORDER BY next_due_at, id
LIMIT ?`, nowNanos, nowNanos, limit)
	if err != nil {
		return nil, fmt.Errorf("list due spark targets: %w", err)
	}
	defer rows.Close()

	var result []DueTarget
	for rows.Next() {
		var target DueTarget
		var nextDueNanos int64
		var isGroup int
		if err := rows.Scan(
			&target.ID, &target.UserID, &target.Message, &target.ConversationID,
			&target.ConversationShortID, &isGroup,
			&target.RetryCount, &nextDueNanos,
		); err != nil {
			return nil, fmt.Errorf("scan due spark target: %w", err)
		}
		target.IsGroup = isGroup != 0
		target.NextDueAt = time.Unix(0, nextDueNanos).UTC()
		result = append(result, target)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate due spark targets: %w", err)
	}
	return result, nil
}

func (s *Store) MarkSendSuccess(ctx context.Context, target DueTarget, now time.Time, schedule DailySchedule) error {
	return s.markSendSuccess(ctx, target, now, schedule.NextDueAt(now))
}

func (s *Store) MarkMessageReplySuccess(ctx context.Context, target DueTarget, now time.Time, schedule DailySchedule) error {
	return s.markSendSuccess(ctx, target, now, schedule.NextDueAtAfterMessage(now))
}

func (s *Store) markSendSuccess(ctx context.Context, target DueTarget, now, nextDue time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin successful spark delivery: %w", err)
	}
	defer tx.Rollback()

	nowNanos := now.UnixNano()
	if _, err := tx.ExecContext(ctx, `
INSERT INTO spark_delivery_attempts(target_id, scheduled_at, attempt_no, status, sent_at, created_at)
VALUES (?, ?, ?, 'succeeded', ?, ?)`,
		target.ID, target.NextDueAt.UnixNano(), target.RetryCount+1, nowNanos, nowNanos); err != nil {
		return fmt.Errorf("record successful spark delivery: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
UPDATE spark_targets SET
    last_outbound_at = ?,
    last_interaction_at = ?,
    next_due_at = ?,
    retry_count = 0,
    next_retry_at = NULL,
    last_error = '',
    updated_at = ?
WHERE id = ?`, nowNanos, nowNanos, nextDue.UnixNano(), nowNanos, target.ID); err != nil {
		return fmt.Errorf("update successful spark state: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit successful spark delivery: %w", err)
	}
	return nil
}

func (s *Store) MarkSendFailure(ctx context.Context, target DueTarget, now time.Time, maxRetries int, retryBackoff time.Duration, schedule DailySchedule, sendErr error) error {
	return s.markSendFailure(ctx, target, now, maxRetries, retryBackoff, schedule.NextDueAt(now), sendErr)
}

func (s *Store) MarkMessageReplyFailure(ctx context.Context, target DueTarget, now time.Time, maxRetries int, retryBackoff time.Duration, schedule DailySchedule, sendErr error) error {
	return s.markSendFailure(ctx, target, now, maxRetries, retryBackoff, schedule.NextDueAtAfterMessage(now), sendErr)
}

func (s *Store) markSendFailure(ctx context.Context, target DueTarget, now time.Time, maxRetries int, retryBackoff time.Duration, exhaustedNextDue time.Time, sendErr error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin failed spark delivery: %w", err)
	}
	defer tx.Rollback()

	nowNanos := now.UnixNano()
	failureCount := target.RetryCount + 1
	message := "send message failed"
	if sendErr != nil {
		message = sendErr.Error()
	}
	if _, err := tx.ExecContext(ctx, `
INSERT INTO spark_delivery_attempts(target_id, scheduled_at, attempt_no, status, error, created_at)
VALUES (?, ?, ?, 'failed', ?, ?)`,
		target.ID, target.NextDueAt.UnixNano(), failureCount, message, nowNanos); err != nil {
		return fmt.Errorf("record failed spark delivery: %w", err)
	}

	var nextDueNanos int64
	var nextRetry any
	if failureCount <= maxRetries {
		backoff := retryBackoff
		for attempt := 1; attempt < failureCount; attempt++ {
			if backoff > (24*time.Hour)/2 {
				backoff = 24 * time.Hour
				break
			}
			backoff *= 2
		}
		nextRetryNanos := now.Add(backoff).UnixNano()
		nextRetry = nextRetryNanos
		nextDueNanos = target.NextDueAt.UnixNano()
	} else {
		nextDueNanos = exhaustedNextDue.UnixNano()
	}
	_, err = tx.ExecContext(ctx, `
UPDATE spark_targets SET
    next_due_at = ?,
    retry_count = ?,
    next_retry_at = ?,
    last_error = ?,
    updated_at = ?
WHERE id = ?`,
		nextDueNanos, retryCountAfterFailure(failureCount, maxRetries), nextRetry, message, nowNanos, target.ID)
	if err != nil {
		return fmt.Errorf("update failed spark state: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit failed spark delivery: %w", err)
	}
	return nil
}

func retryCountAfterFailure(failureCount, maxRetries int) int {
	if failureCount <= maxRetries {
		return failureCount
	}
	return 0
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

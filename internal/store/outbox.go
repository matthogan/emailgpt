package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

func (tx *Tx) InsertOutboxEvent(ctx context.Context, eventType, aggregateType, aggregateID, payloadJSON string) error {
	now := nowString()
	_, err := tx.exec(ctx, `INSERT INTO outbox_events(event_type, aggregate_type, aggregate_id, payload_json, available_at, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		eventType, aggregateType, aggregateID, nullString(payloadJSON), now, now, now)
	return err
}

func (db *DB) InsertOutboxEvent(ctx context.Context, eventType, aggregateType, aggregateID, payloadJSON string) error {
	return db.WithTx(ctx, func(tx *Tx) error {
		return tx.InsertOutboxEvent(ctx, eventType, aggregateType, aggregateID, payloadJSON)
	})
}

func (db *DB) ClaimOutbox(ctx context.Context, owner string, batch int, lease time.Duration) ([]OutboxEvent, error) {
	if batch <= 0 {
		batch = 10
	}
	now := time.Now().UTC()
	rows, err := db.sql.QueryContext(ctx, `
UPDATE outbox_events
SET status = 'leased',
    locked_until = ?,
    lease_owner = ?,
    attempts = attempts + 1,
    updated_at = ?
WHERE id IN (
    SELECT id
    FROM outbox_events
    WHERE status = 'pending'
      AND available_at <= ?
      AND (locked_until IS NULL OR locked_until <= ?)
    ORDER BY available_at ASC, id ASC
    LIMIT ?
)
RETURNING id, event_type, aggregate_type, aggregate_id, payload_json, status, attempts, available_at, locked_until, lease_owner, last_error, created_at, updated_at`,
		now.Add(lease).Format(time.RFC3339Nano), owner, now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano), batch)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var events []OutboxEvent
	for rows.Next() {
		ev, err := scanOutbox(rows)
		if err != nil {
			return nil, err
		}
		events = append(events, ev)
	}
	return events, rows.Err()
}

func scanOutbox(row interface{ Scan(dest ...any) error }) (OutboxEvent, error) {
	var ev OutboxEvent
	err := row.Scan(&ev.ID, &ev.EventType, &ev.AggregateType, &ev.AggregateID, &ev.PayloadJSON, &ev.Status, &ev.Attempts, &ev.AvailableAt, &ev.LockedUntil, &ev.LeaseOwner, &ev.LastError, &ev.CreatedAt, &ev.UpdatedAt)
	return ev, err
}

func (db *DB) CompleteOutbox(ctx context.Context, id int64) error {
	_, err := db.sql.ExecContext(ctx, `UPDATE outbox_events SET status = 'done', locked_until = NULL, updated_at = ? WHERE id = ?`, nowString(), id)
	return err
}

func (db *DB) DeadLetterOutbox(ctx context.Context, id int64, errText string) error {
	_, err := db.sql.ExecContext(ctx, `UPDATE outbox_events SET status = 'dead_letter', locked_until = NULL, lease_owner = NULL, last_error = ?, updated_at = ? WHERE id = ?`,
		errText, nowString(), id)
	return err
}

func (db *DB) FailOutbox(ctx context.Context, id int64, errText string, maxAttempts int, delay time.Duration) error {
	var attempts int
	if err := db.sql.QueryRowContext(ctx, `SELECT attempts FROM outbox_events WHERE id = ?`, id).Scan(&attempts); err != nil {
		return err
	}
	status := "pending"
	if attempts >= maxAttempts {
		status = "dead_letter"
	}
	availableAt := time.Now().UTC().Add(delay).Format(time.RFC3339Nano)
	_, err := db.sql.ExecContext(ctx, `UPDATE outbox_events SET status = ?, available_at = ?, locked_until = NULL, lease_owner = NULL, last_error = ?, updated_at = ? WHERE id = ?`,
		status, availableAt, errText, nowString(), id)
	return err
}

func (db *DB) RequeueExpiredLeases(ctx context.Context) (int64, error) {
	now := nowString()
	res, err := db.sql.ExecContext(ctx, `UPDATE outbox_events SET status = 'pending', locked_until = NULL, lease_owner = NULL, updated_at = ? WHERE status = 'leased' AND locked_until <= ?`, now, now)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (db *DB) ListOutbox(ctx context.Context, limit int) ([]OutboxEvent, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := db.sql.QueryContext(ctx, `SELECT id, event_type, aggregate_type, aggregate_id, payload_json, status, attempts, available_at, locked_until, lease_owner, last_error, created_at, updated_at
FROM outbox_events ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []OutboxEvent
	for rows.Next() {
		ev, err := scanOutbox(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}

func (db *DB) ListOutboxByStatus(ctx context.Context, status string, limit int) ([]OutboxEvent, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := db.sql.QueryContext(ctx, `SELECT id, event_type, aggregate_type, aggregate_id, payload_json, status, attempts, available_at, locked_until, lease_owner, last_error, created_at, updated_at
FROM outbox_events WHERE status = ? ORDER BY id DESC LIMIT ?`, status, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []OutboxEvent
	for rows.Next() {
		ev, err := scanOutbox(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}

func (db *DB) QueueDepth(ctx context.Context) (pending, leased, dead int, err error) {
	rows, err := db.sql.QueryContext(ctx, `SELECT status, COUNT(*) FROM outbox_events GROUP BY status`)
	if err != nil {
		return 0, 0, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var status string
		var count int
		if err := rows.Scan(&status, &count); err != nil {
			return 0, 0, 0, err
		}
		switch status {
		case "pending":
			pending = count
		case "leased":
			leased = count
		case "dead_letter":
			dead = count
		}
	}
	return pending, leased, dead, rows.Err()
}

func (db *DB) ActiveOutboxCount(ctx context.Context) (int, error) {
	var count int
	now := nowString()
	err := db.sql.QueryRowContext(ctx, `SELECT COUNT(*) FROM outbox_events WHERE status = 'leased' OR (status = 'pending' AND available_at <= ?)`, now).Scan(&count)
	return count, err
}

func (db *DB) RetryRequest(ctx context.Context, requestID string) error {
	return db.WithTx(ctx, func(tx *Tx) error {
		var status string
		if err := tx.tx.QueryRowContext(ctx, `SELECT status FROM email_requests WHERE id = ?`, requestID).Scan(&status); err != nil {
			return err
		}
		if status == "send_ambiguous" {
			return errors.New("send is ambiguous; run request reconcile before retrying")
		}
		eventType := "email.request.ingested"
		nextStatus := "llm_pending"
		if status == "send_failed" || status == "send_pending" {
			eventType = "email.response.ready"
			nextStatus = "send_pending"
		}
		if err := tx.SetRequestStatus(ctx, requestID, nextStatus, ""); err != nil {
			return err
		}
		return tx.InsertOutboxEvent(ctx, eventType, "email_request", requestID, "")
	})
}

var ErrNoRows = sql.ErrNoRows

package store

import (
	"context"
	"database/sql"
	"net/mail"
	"strings"
	"time"
)

func nullString(v string) any {
	if v == "" {
		return nil
	}
	return v
}

func (db *DB) RequestExists(ctx context.Context, provider, mailbox, providerMessageID string) (bool, error) {
	var one int
	err := db.sql.QueryRowContext(ctx, `SELECT 1 FROM email_requests WHERE provider = ? AND mailbox = ? AND provider_message_id = ?`, provider, mailbox, providerMessageID).Scan(&one)
	if err == nil {
		return true, nil
	}
	if err == sql.ErrNoRows {
		return false, nil
	}
	return false, err
}

func (db *DB) RequestExistsByRFC822MessageID(ctx context.Context, provider, mailbox, rfc822MessageID string) (bool, error) {
	if rfc822MessageID == "" {
		return false, nil
	}
	var one int
	err := db.sql.QueryRowContext(ctx, `SELECT 1 FROM email_requests WHERE provider = ? AND mailbox = ? AND rfc822_message_id = ? LIMIT 1`, provider, mailbox, rfc822MessageID).Scan(&one)
	if err == nil {
		return true, nil
	}
	if err == sql.ErrNoRows {
		return false, nil
	}
	return false, err
}

func (db *DB) CountAcceptedRequestsSince(ctx context.Context, since time.Time) (int, error) {
	var count int
	err := db.sql.QueryRowContext(ctx, `SELECT COUNT(*) FROM email_requests WHERE status <> 'ignored' AND created_at >= ?`, since.UTC().Format(time.RFC3339Nano)).Scan(&count)
	return count, err
}

func (db *DB) CountAcceptedRequestsBySenderSince(ctx context.Context, fromAddr string, since time.Time) (int, error) {
	var count int
	addr := normalizeStoredAddr(fromAddr)
	err := db.sql.QueryRowContext(ctx, `SELECT COUNT(*) FROM email_requests WHERE status <> 'ignored' AND LOWER(from_addr) = ? AND created_at >= ?`, addr, since.UTC().Format(time.RFC3339Nano)).Scan(&count)
	return count, err
}

func (db *DB) ListSenderRateStates(ctx context.Context, hourSince, monthSince time.Time) ([]SenderRateState, error) {
	rows, err := db.sql.QueryContext(ctx, `
SELECT LOWER(from_addr) AS normalized_from_addr,
       SUM(CASE WHEN created_at >= ? THEN 1 ELSE 0 END) AS hour_count,
       COUNT(*) AS month_count
FROM email_requests
WHERE status <> 'ignored'
  AND created_at >= ?
GROUP BY normalized_from_addr
ORDER BY month_count DESC, hour_count DESC, normalized_from_addr ASC`,
		hourSince.UTC().Format(time.RFC3339Nano), monthSince.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var states []SenderRateState
	for rows.Next() {
		var state SenderRateState
		if err := rows.Scan(&state.FromAddr, &state.HourCount, &state.MonthCount); err != nil {
			return nil, err
		}
		states = append(states, state)
	}
	return states, rows.Err()
}

func (db *DB) InsertRequestWithOutbox(ctx context.Context, req NewEmailRequest, eventType string) error {
	return db.WithTx(ctx, func(tx *Tx) error {
		if err := tx.InsertEmailRequest(ctx, req); err != nil {
			return err
		}
		return tx.InsertOutboxEvent(ctx, eventType, "email_request", req.ID, "")
	})
}

func (db *DB) InsertIgnoredRequest(ctx context.Context, req NewEmailRequest, reason string) error {
	req.Status = "ignored"
	return db.WithTx(ctx, func(tx *Tx) error {
		if err := tx.InsertEmailRequest(ctx, req); err != nil {
			return err
		}
		return tx.SetRequestStatus(ctx, req.ID, "ignored", reason)
	})
}

func (tx *Tx) InsertEmailRequest(ctx context.Context, req NewEmailRequest) error {
	now := nowString()
	if req.Status == "" {
		req.Status = "llm_pending"
	}
	req.FromAddr = normalizeStoredAddr(req.FromAddr)
	req.ReplyToAddr = normalizeStoredAddr(req.ReplyToAddr)
	req.ToAddr = normalizeStoredAddr(req.ToAddr)
	_, err := tx.exec(ctx, `
INSERT INTO email_requests (
 id, provider, mailbox, provider_message_id, provider_thread_id, rfc822_message_id,
 from_addr, from_name, reply_to_addr, to_addr, subject, subject_prefix, normalized_body,
 raw_snippet, raw_payload_json, received_at, detected_at, status, created_at, updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		req.ID, req.Provider, req.Mailbox, req.ProviderMessageID, nullString(req.ProviderThreadID), nullString(req.RFC822MessageID),
		req.FromAddr, nullString(req.FromName), nullString(req.ReplyToAddr), nullString(req.ToAddr), req.Subject, req.SubjectPrefix, req.NormalizedBody,
		nullString(req.RawSnippet), nullString(req.RawPayloadJSON), nullString(req.ReceivedAt), now, req.Status, now, now)
	return err
}

func normalizeStoredAddr(raw string) string {
	raw = strings.TrimSpace(raw)
	if parsed, err := mail.ParseAddress(raw); err == nil && parsed.Address != "" {
		return strings.ToLower(parsed.Address)
	}
	return strings.ToLower(raw)
}

func (db *DB) GetRequest(ctx context.Context, id string) (EmailRequest, error) {
	row := db.sql.QueryRowContext(ctx, `SELECT id, provider, mailbox, provider_message_id, provider_thread_id, rfc822_message_id,
from_addr, from_name, reply_to_addr, to_addr, subject, subject_prefix, normalized_body,
raw_snippet, raw_payload_json, received_at, detected_at, status, retry_count, last_error, created_at, updated_at
FROM email_requests WHERE id = ?`, id)
	return scanRequest(row)
}

func (db *DB) LatestRequestResponse(ctx context.Context, requestID string) (EmailRequest, LLMResponse, error) {
	req, err := db.GetRequest(ctx, requestID)
	if err != nil {
		return EmailRequest{}, LLMResponse{}, err
	}
	resp, err := db.GetLatestResponse(ctx, requestID)
	return req, resp, err
}

type rowScanner interface{ Scan(dest ...any) error }

func scanRequest(row rowScanner) (EmailRequest, error) {
	var req EmailRequest
	err := row.Scan(&req.ID, &req.Provider, &req.Mailbox, &req.ProviderMessageID, &req.ProviderThreadID, &req.RFC822MessageID,
		&req.FromAddr, &req.FromName, &req.ReplyToAddr, &req.ToAddr, &req.Subject, &req.SubjectPrefix, &req.NormalizedBody,
		&req.RawSnippet, &req.RawPayloadJSON, &req.ReceivedAt, &req.DetectedAt, &req.Status, &req.RetryCount, &req.LastError, &req.CreatedAt, &req.UpdatedAt)
	return req, err
}

func (db *DB) SetRequestStatus(ctx context.Context, id, status, errText string) error {
	_, err := db.sql.ExecContext(ctx, `UPDATE email_requests SET status = ?, last_error = ?, updated_at = ? WHERE id = ?`, status, nullString(errText), nowString(), id)
	return err
}

func (tx *Tx) SetRequestStatus(ctx context.Context, id, status, errText string) error {
	_, err := tx.exec(ctx, `UPDATE email_requests SET status = ?, last_error = ?, updated_at = ? WHERE id = ?`, status, nullString(errText), nowString(), id)
	return err
}

func (db *DB) ListRequestsByStatus(ctx context.Context, status string, limit int) ([]EmailRequest, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := db.sql.QueryContext(ctx, `SELECT id, provider, mailbox, provider_message_id, provider_thread_id, rfc822_message_id,
from_addr, from_name, reply_to_addr, to_addr, subject, subject_prefix, normalized_body,
raw_snippet, raw_payload_json, received_at, detected_at, status, retry_count, last_error, created_at, updated_at
FROM email_requests WHERE status = ? ORDER BY created_at DESC LIMIT ?`, status, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EmailRequest
	for rows.Next() {
		req, err := scanRequest(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, req)
	}
	return out, rows.Err()
}

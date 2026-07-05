package store

import (
	"context"
	"database/sql"
	"errors"
)

func (db *DB) CreateSend(ctx context.Context, send NewEmailSend) error {
	now := nowString()
	_, err := db.sql.ExecContext(ctx, `
INSERT INTO email_sends (
 id, request_id, response_id, provider, mode, provider_thread_id, to_addr, subject, body_text,
 raw_message, idempotency_key, outbound_message_id, emailgpt_request_header, emailgpt_send_header,
 status, created_at, updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'pending', ?, ?)`,
		send.ID, send.RequestID, send.ResponseID, send.Provider, send.Mode, nullString(send.ProviderThreadID), send.ToAddr, send.Subject,
		send.BodyText, nullString(send.RawMessage), send.IdempotencyKey, nullString(send.OutboundMessageID), nullString(send.EmailGPTRequestHeader),
		nullString(send.EmailGPTSendHeader), now, now)
	return err
}

func (db *DB) SetSendSending(ctx context.Context, sendID string) error {
	return db.WithTx(ctx, func(tx *Tx) error {
		var requestID string
		if err := tx.tx.QueryRowContext(ctx, `SELECT request_id FROM email_sends WHERE id = ?`, sendID).Scan(&requestID); err != nil {
			return err
		}
		if _, err := tx.exec(ctx, `UPDATE email_sends SET status = 'sending', updated_at = ? WHERE id = ?`, nowString(), sendID); err != nil {
			return err
		}
		return tx.SetRequestStatus(ctx, requestID, "sending", "")
	})
}

func (db *DB) MarkSendComplete(ctx context.Context, sendID, status, providerMessageID, providerDraftID string) error {
	return db.WithTx(ctx, func(tx *Tx) error {
		var requestID string
		if err := tx.tx.QueryRowContext(ctx, `SELECT request_id FROM email_sends WHERE id = ?`, sendID).Scan(&requestID); err != nil {
			return err
		}
		now := nowString()
		if status == "sent" {
			if _, err := tx.exec(ctx, `UPDATE email_sends SET status = 'sent', provider_message_id = ?, sent_at = ?, updated_at = ? WHERE id = ?`, nullString(providerMessageID), now, now, sendID); err != nil {
				return err
			}
			return tx.SetRequestStatus(ctx, requestID, "sent", "")
		}
		if _, err := tx.exec(ctx, `UPDATE email_sends SET status = 'drafted', provider_draft_id = ?, drafted_at = ?, updated_at = ? WHERE id = ?`, nullString(providerDraftID), now, now, sendID); err != nil {
			return err
		}
		return tx.SetRequestStatus(ctx, requestID, "drafted", "")
	})
}

func (db *DB) MarkSendReconciled(ctx context.Context, sendID, status, providerMessageID, providerDraftID, providerThreadID string) error {
	return db.WithTx(ctx, func(tx *Tx) error {
		var requestID string
		if err := tx.tx.QueryRowContext(ctx, `SELECT request_id FROM email_sends WHERE id = ?`, sendID).Scan(&requestID); err != nil {
			return err
		}
		now := nowString()
		switch status {
		case "sent":
			if _, err := tx.exec(ctx, `UPDATE email_sends SET status = 'sent', provider_message_id = ?, provider_thread_id = ?, sent_at = COALESCE(sent_at, ?), reconciled_at = ?, reconciliation_status = 'found_sent', updated_at = ? WHERE id = ?`,
				nullString(providerMessageID), nullString(providerThreadID), now, now, now, sendID); err != nil {
				return err
			}
			return tx.SetRequestStatus(ctx, requestID, "sent", "")
		case "drafted":
			if _, err := tx.exec(ctx, `UPDATE email_sends SET status = 'drafted', provider_message_id = ?, provider_draft_id = ?, provider_thread_id = ?, drafted_at = COALESCE(drafted_at, ?), reconciled_at = ?, reconciliation_status = 'found_drafted', updated_at = ? WHERE id = ?`,
				nullString(providerMessageID), nullString(providerDraftID), nullString(providerThreadID), now, now, now, sendID); err != nil {
				return err
			}
			return tx.SetRequestStatus(ctx, requestID, "drafted", "")
		default:
			return errors.New("reconciled send status must be sent or drafted")
		}
	})
}

func (db *DB) MarkSendReconciliationNotFound(ctx context.Context, sendID, reason string) error {
	return db.WithTx(ctx, func(tx *Tx) error {
		var requestID string
		if err := tx.tx.QueryRowContext(ctx, `SELECT request_id FROM email_sends WHERE id = ?`, sendID).Scan(&requestID); err != nil {
			return err
		}
		now := nowString()
		if _, err := tx.exec(ctx, `UPDATE email_sends SET status = 'ambiguous', error = ?, reconciled_at = ?, reconciliation_status = 'not_found', updated_at = ? WHERE id = ?`,
			reason, now, now, sendID); err != nil {
			return err
		}
		return tx.SetRequestStatus(ctx, requestID, "send_ambiguous", reason)
	})
}

func (db *DB) MarkSendFailed(ctx context.Context, sendID, requestID, status, errText string) error {
	return db.WithTx(ctx, func(tx *Tx) error {
		if sendID != "" {
			if _, err := tx.exec(ctx, `UPDATE email_sends SET status = ?, error = ?, updated_at = ? WHERE id = ?`, status, errText, nowString(), sendID); err != nil {
				return err
			}
		}
		reqStatus := "send_failed"
		if status == "ambiguous" {
			reqStatus = "send_ambiguous"
		}
		return tx.SetRequestStatus(ctx, requestID, reqStatus, errText)
	})
}

func (db *DB) MarkStaleSendingAmbiguous(ctx context.Context, before string) (int64, error) {
	var count int64
	err := db.WithTx(ctx, func(tx *Tx) error {
		now := nowString()
		res, err := tx.exec(ctx, `UPDATE email_requests SET status = 'send_ambiguous', last_error = 'send left in sending state before startup', updated_at = ? WHERE status = 'sending' AND updated_at < ?`, now, before)
		if err != nil {
			return err
		}
		count, err = res.RowsAffected()
		if err != nil {
			return err
		}
		_, err = tx.exec(ctx, `UPDATE email_sends SET status = 'ambiguous', error = 'send left in sending state before startup', updated_at = ? WHERE status = 'sending' AND updated_at < ?`, now, before)
		return err
	})
	return count, err
}

func (db *DB) GetSendByRequestMode(ctx context.Context, requestID, mode string) (EmailSend, error) {
	row := db.sql.QueryRowContext(ctx, `SELECT id, request_id, response_id, provider, mode, provider_message_id, provider_draft_id, provider_thread_id,
to_addr, subject, body_text, raw_message, idempotency_key, outbound_message_id, emailgpt_request_header, emailgpt_send_header,
sent_at, drafted_at, status, error, reconciled_at, reconciliation_status, created_at, updated_at
FROM email_sends WHERE request_id = ? AND mode = ?`, requestID, mode)
	return scanSend(row)
}

func (db *DB) GetLatestSendByRequestID(ctx context.Context, requestID string) (EmailSend, error) {
	row := db.sql.QueryRowContext(ctx, `SELECT id, request_id, response_id, provider, mode, provider_message_id, provider_draft_id, provider_thread_id,
to_addr, subject, body_text, raw_message, idempotency_key, outbound_message_id, emailgpt_request_header, emailgpt_send_header,
sent_at, drafted_at, status, error, reconciled_at, reconciliation_status, created_at, updated_at
FROM email_sends WHERE request_id = ? ORDER BY created_at DESC LIMIT 1`, requestID)
	return scanSend(row)
}

func (db *DB) ListAmbiguousSends(ctx context.Context, limit int) ([]EmailSend, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := db.sql.QueryContext(ctx, `SELECT id, request_id, response_id, provider, mode, provider_message_id, provider_draft_id, provider_thread_id,
to_addr, subject, body_text, raw_message, idempotency_key, outbound_message_id, emailgpt_request_header, emailgpt_send_header,
sent_at, drafted_at, status, error, reconciled_at, reconciliation_status, created_at, updated_at
FROM email_sends WHERE status IN ('sending', 'ambiguous') ORDER BY updated_at ASC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var sends []EmailSend
	for rows.Next() {
		send, err := scanSend(rows)
		if err != nil {
			return nil, err
		}
		sends = append(sends, send)
	}
	return sends, rows.Err()
}

func scanSend(row interface{ Scan(dest ...any) error }) (EmailSend, error) {
	var send EmailSend
	err := row.Scan(&send.ID, &send.RequestID, &send.ResponseID, &send.Provider, &send.Mode, &send.ProviderMessageID, &send.ProviderDraftID, &send.ProviderThreadID,
		&send.ToAddr, &send.Subject, &send.BodyText, &send.RawMessage, &send.IdempotencyKey, &send.OutboundMessageID, &send.EmailGPTRequestHeader, &send.EmailGPTSendHeader,
		&send.SentAt, &send.DraftedAt, &send.Status, &send.Error, &send.ReconciledAt, &send.ReconciliationStatus, &send.CreatedAt, &send.UpdatedAt)
	if err == sql.ErrNoRows {
		return send, err
	}
	return send, err
}

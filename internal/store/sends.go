package store

import (
	"context"
	"database/sql"
)

func (db *DB) CreateSend(ctx context.Context, send NewEmailSend) error {
	now := nowString()
	_, err := db.sql.ExecContext(ctx, `
INSERT INTO email_sends (
 id, request_id, response_id, provider, mode, provider_thread_id, to_addr, subject, body_text,
 raw_message, idempotency_key, status, created_at, updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'pending', ?, ?)`,
		send.ID, send.RequestID, send.ResponseID, send.Provider, send.Mode, nullString(send.ProviderThreadID), send.ToAddr, send.Subject,
		send.BodyText, nullString(send.RawMessage), send.IdempotencyKey, now, now)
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
	res, err := db.sql.ExecContext(ctx, `UPDATE email_requests SET status = 'send_ambiguous', last_error = 'send left in sending state before startup', updated_at = ? WHERE status = 'sending' AND updated_at < ?`, nowString(), before)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (db *DB) GetSendByRequestMode(ctx context.Context, requestID, mode string) (EmailSend, error) {
	row := db.sql.QueryRowContext(ctx, `SELECT id, request_id, response_id, provider, mode, provider_message_id, provider_draft_id, provider_thread_id,
to_addr, subject, body_text, raw_message, idempotency_key, sent_at, drafted_at, status, error, created_at, updated_at
FROM email_sends WHERE request_id = ? AND mode = ?`, requestID, mode)
	var send EmailSend
	err := row.Scan(&send.ID, &send.RequestID, &send.ResponseID, &send.Provider, &send.Mode, &send.ProviderMessageID, &send.ProviderDraftID, &send.ProviderThreadID,
		&send.ToAddr, &send.Subject, &send.BodyText, &send.RawMessage, &send.IdempotencyKey, &send.SentAt, &send.DraftedAt, &send.Status, &send.Error, &send.CreatedAt, &send.UpdatedAt)
	if err == sql.ErrNoRows {
		return send, err
	}
	return send, err
}

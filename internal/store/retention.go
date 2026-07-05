package store

import (
	"context"
	"time"
)

type CleanupOptions struct {
	RawPayloadBefore  time.Time
	RequestBodyBefore time.Time
	ResponseBefore    time.Time
	Vacuum            bool
}

func (db *DB) Cleanup(ctx context.Context, opts CleanupOptions) error {
	if !opts.RawPayloadBefore.IsZero() {
		if _, err := db.sql.ExecContext(ctx, `UPDATE email_requests SET raw_payload_json = NULL, updated_at = ? WHERE created_at < ?`, nowString(), opts.RawPayloadBefore.UTC().Format(time.RFC3339Nano)); err != nil {
			return err
		}
		if _, err := db.sql.ExecContext(ctx, `UPDATE llm_responses SET request_json = NULL, response_json = NULL WHERE created_at < ?`, opts.RawPayloadBefore.UTC().Format(time.RFC3339Nano)); err != nil {
			return err
		}
	}
	if !opts.RequestBodyBefore.IsZero() {
		if _, err := db.sql.ExecContext(ctx, `UPDATE email_requests SET normalized_body = '[redacted by retention policy]', updated_at = ? WHERE created_at < ?`, nowString(), opts.RequestBodyBefore.UTC().Format(time.RFC3339Nano)); err != nil {
			return err
		}
	}
	if !opts.ResponseBefore.IsZero() {
		if _, err := db.sql.ExecContext(ctx, `UPDATE llm_responses SET response_text = '[redacted by retention policy]' WHERE created_at < ?`, opts.ResponseBefore.UTC().Format(time.RFC3339Nano)); err != nil {
			return err
		}
	}
	if _, err := db.sql.ExecContext(ctx, `PRAGMA wal_checkpoint(FULL);`); err != nil {
		return err
	}
	if opts.Vacuum {
		_, err := db.sql.ExecContext(ctx, `VACUUM;`)
		return err
	}
	return nil
}

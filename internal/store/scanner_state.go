package store

import (
	"context"
	"database/sql"
)

type ScannerState struct {
	Provider             string
	Mailbox              string
	LastSuccessfulScanAt sql.NullString
	LastHistoryID        sql.NullString
	LastError            sql.NullString
	UpdatedAt            string
}

func (db *DB) GetScannerState(ctx context.Context, provider, mailbox string) (ScannerState, error) {
	row := db.sql.QueryRowContext(ctx, `
SELECT provider, mailbox, last_successful_scan_at, last_history_id, last_error, updated_at
FROM scanner_state
WHERE provider = ? AND mailbox = ?`, provider, mailbox)
	var state ScannerState
	err := row.Scan(&state.Provider, &state.Mailbox, &state.LastSuccessfulScanAt, &state.LastHistoryID, &state.LastError, &state.UpdatedAt)
	return state, err
}

func (db *DB) UpsertScannerSuccess(ctx context.Context, provider, mailbox, historyID string) error {
	now := nowString()
	_, err := db.sql.ExecContext(ctx, `
INSERT INTO scanner_state(provider, mailbox, last_successful_scan_at, last_history_id, last_error, updated_at)
VALUES(?, ?, ?, ?, NULL, ?)
ON CONFLICT(provider, mailbox) DO UPDATE SET
    last_successful_scan_at = excluded.last_successful_scan_at,
    last_history_id = COALESCE(excluded.last_history_id, scanner_state.last_history_id),
    last_error = NULL,
    updated_at = excluded.updated_at`,
		provider, mailbox, now, nullString(historyID), now)
	return err
}

func (db *DB) SetScannerError(ctx context.Context, provider, mailbox, errText string) error {
	now := nowString()
	_, err := db.sql.ExecContext(ctx, `
INSERT INTO scanner_state(provider, mailbox, last_error, updated_at)
VALUES(?, ?, ?, ?)
ON CONFLICT(provider, mailbox) DO UPDATE SET
    last_error = excluded.last_error,
    updated_at = excluded.updated_at`,
		provider, mailbox, nullString(errText), now)
	return err
}

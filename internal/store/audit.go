package store

import "context"

func (db *DB) Audit(ctx context.Context, entityType, entityID, action, actor, detailJSON string) error {
	if actor == "" {
		actor = "system"
	}
	_, err := db.sql.ExecContext(ctx, `INSERT INTO audit_log(entity_type, entity_id, action, actor, detail_json, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		entityType, entityID, action, actor, nullString(detailJSON), nowString())
	return err
}

package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"hwj-gowork-108/internal/domain"
)

type auditRepo struct{ db DBTX }

func (r *auditRepo) Insert(ctx context.Context, e *domain.AuditEvent) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO audit_events(id, entity_type, entity_id, action, actor, payload, created_at) VALUES(?,?,?,?,?,?,?)`,
		e.ID, e.EntityType, e.EntityID, e.Action, e.Actor, e.Payload, e.CreatedAt)
	return err
}

func (r *auditRepo) List(ctx context.Context, entityType, entityID string, p domain.Page) ([]domain.AuditEvent, error) {
	where, args := pageClause(p.Cursor)
	base := `SELECT id, entity_type, entity_id, action, actor, payload, created_at FROM audit_events WHERE 1=1`
	if entityType != "" {
		base += ` AND entity_type = ?`
		args = append([]any{entityType}, args...)
	}
	if entityID != "" {
		base += ` AND entity_id = ?`
		args = append(args, entityID)
	}
	rows, err := r.db.QueryContext(ctx, base+where+` ORDER BY id LIMIT ?`, append(args, p.Limit+1)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.AuditEvent
	for rows.Next() {
		var e domain.AuditEvent
		if err := rows.Scan(&e.ID, &e.EntityType, &e.EntityID, &e.Action, &e.Actor, &e.Payload, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

type idempotencyRepo struct{ db DBTX }

func (r *idempotencyRepo) Get(ctx context.Context, scope, key string) (int, string, []byte, bool, error) {
	var statusCode int
	var reqHash, resp string
	err := r.db.QueryRowContext(ctx,
		`SELECT status_code, request_hash, response FROM idempotency_keys WHERE scope = ? AND key = ?`, scope, key).
		Scan(&statusCode, &reqHash, &resp)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", nil, false, nil
	}
	if err != nil {
		return 0, "", nil, false, err
	}
	return statusCode, reqHash, []byte(resp), true, nil
}

func (r *idempotencyRepo) Save(ctx context.Context, scope, key, requestHash string, statusCode int, response []byte) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO idempotency_keys(scope, key, request_hash, status_code, response, created_at)
		 VALUES(?,?,?,?,?,strftime('%s000','now'))
		 ON CONFLICT(scope, key) DO NOTHING`,
		scope, key, requestHash, statusCode, string(response))
	return err
}

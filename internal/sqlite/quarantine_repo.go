package sqlite

import (
	"context"
	"database/sql"

	"hwj-gowork-108/internal/domain"
)

type quarantineZoneRepo struct{ db DBTX }

func (r *quarantineZoneRepo) Create(ctx context.Context, z *domain.QuarantineZone) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO quarantine_zones(id, sea_area_id, name, capacity, status, created_at, version) VALUES(?,?,?,?,?,?,?)`,
		z.ID, z.SeaAreaID, z.Name, z.Capacity, z.Status, z.CreatedAt, z.Version)
	return err
}

func (r *quarantineZoneRepo) Get(ctx context.Context, id string) (*domain.QuarantineZone, error) {
	var z domain.QuarantineZone
	err := r.db.QueryRowContext(ctx,
		`SELECT id, sea_area_id, name, capacity, status, created_at, version FROM quarantine_zones WHERE id = ?`, id).
		Scan(&z.ID, &z.SeaAreaID, &z.Name, &z.Capacity, &z.Status, &z.CreatedAt, &z.Version)
	if err != nil {
		return nil, notFoundOnNoRows(err, "隔离区")
	}
	return &z, nil
}

type quarantineRepo struct{ db DBTX }

const quarantineCols = `id, batch_id, zone_id, result_id, reason, started_at, deadline, status, released_at, version`

func scanQuarantine(row interface{ Scan(...any) error }) (*domain.QuarantineRecord, error) {
	var q domain.QuarantineRecord
	var released sql.NullInt64
	err := row.Scan(&q.ID, &q.BatchID, &q.ZoneID, &q.ResultID, &q.Reason, &q.StartedAt,
		&q.Deadline, &q.Status, &released, &q.Version)
	if err != nil {
		return nil, notFoundOnNoRows(err, "隔离记录")
	}
	q.ReleasedAt = scanNullInt64(&released)
	return &q, nil
}

func (r *quarantineRepo) Create(ctx context.Context, q *domain.QuarantineRecord) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO quarantine_records(`+quarantineCols+`) VALUES(?,?,?,?,?,?,?,?,?,?)`,
		q.ID, q.BatchID, q.ZoneID, q.ResultID, q.Reason, q.StartedAt, q.Deadline, q.Status,
		nullInt64(q.ReleasedAt), q.Version)
	return err
}

func (r *quarantineRepo) Get(ctx context.Context, id string) (*domain.QuarantineRecord, error) {
	return scanQuarantine(r.db.QueryRowContext(ctx,
		`SELECT `+quarantineCols+` FROM quarantine_records WHERE id = ?`, id))
}

func (r *quarantineRepo) ActiveByBatch(ctx context.Context, batchID string) (*domain.QuarantineRecord, error) {
	return scanQuarantine(r.db.QueryRowContext(ctx,
		`SELECT `+quarantineCols+` FROM quarantine_records WHERE batch_id = ? AND status = 'active'`, batchID))
}

// Release 解除隔离（乐观锁 + 仅 active 可迁移）。
func (r *quarantineRepo) Release(ctx context.Context, id string, version int, now int64) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE quarantine_records SET status='released', released_at=?, version=version+1
		 WHERE id=? AND version=? AND status='active'`, now, id, version)
	if err != nil {
		return err
	}
	return stateGuard(res, "隔离记录", "隔离记录已解除或版本冲突")
}

// MarkOverdue 作业用：超期未解除标记 overdue；返回是否迁移。
func (r *quarantineRepo) MarkOverdue(ctx context.Context, id string) (bool, error) {
	res, err := r.db.ExecContext(ctx,
		`UPDATE quarantine_records SET status='overdue', version=version+1 WHERE id=? AND status='active'`, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (r *quarantineRepo) ListActivePastDeadline(ctx context.Context, now int64, limit int) ([]domain.QuarantineRecord, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+quarantineCols+` FROM quarantine_records WHERE status='active' AND deadline < ? ORDER BY id LIMIT ?`,
		now, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.QuarantineRecord
	for rows.Next() {
		q, err := scanQuarantine(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *q)
	}
	return out, rows.Err()
}

func (r *quarantineRepo) List(ctx context.Context, batchID string, p domain.Page) ([]domain.QuarantineRecord, error) {
	where, args := pageClause(p.Cursor)
	base := `SELECT ` + quarantineCols + ` FROM quarantine_records WHERE 1=1`
	if batchID != "" {
		base += ` AND batch_id = ?`
		args = append([]any{batchID}, args...)
	}
	rows, err := r.db.QueryContext(ctx, base+where+` ORDER BY id LIMIT ?`, append(args, p.Limit+1)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.QuarantineRecord
	for rows.Next() {
		q, err := scanQuarantine(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *q)
	}
	return out, rows.Err()
}

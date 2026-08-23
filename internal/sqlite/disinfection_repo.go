package sqlite

import (
	"context"
	"database/sql"

	"hwj-gowork-108/internal/domain"
)

type disinfectionRepo struct{ db DBTX }

const disinfectionCols = `id, target_type, target_id, batch_id, agent, dose, operator, started_at, expires_at, status, closed_at, version`

func scanDisinfection(row interface{ Scan(...any) error }) (*domain.DisinfectionBatch, error) {
	var d domain.DisinfectionBatch
	var closedAt sql.NullInt64
	err := row.Scan(&d.ID, &d.TargetType, &d.TargetID, &d.BatchID, &d.Agent, &d.Dose, &d.Operator,
		&d.StartedAt, &d.ExpiresAt, &d.Status, &closedAt, &d.Version)
	if err != nil {
		return nil, notFoundOnNoRows(err, "消毒批次")
	}
	d.ClosedAt = scanNullInt64(&closedAt)
	return &d, nil
}

func (r *disinfectionRepo) Create(ctx context.Context, d *domain.DisinfectionBatch) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO disinfection_batches(`+disinfectionCols+`) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		d.ID, d.TargetType, d.TargetID, d.BatchID, d.Agent, d.Dose, d.Operator,
		d.StartedAt, d.ExpiresAt, d.Status, nullInt64(d.ClosedAt), d.Version)
	return err
}

func (r *disinfectionRepo) Get(ctx context.Context, id string) (*domain.DisinfectionBatch, error) {
	return scanDisinfection(r.db.QueryRowContext(ctx,
		`SELECT `+disinfectionCols+` FROM disinfection_batches WHERE id = ?`, id))
}

// Close 关闭消毒记录（乐观锁 + 仅 active 可迁移）。
func (r *disinfectionRepo) Close(ctx context.Context, id string, version int, now int64) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE disinfection_batches SET status='closed', closed_at=?, version=version+1
		 WHERE id=? AND version=? AND status='active'`, now, id, version)
	if err != nil {
		return err
	}
	return stateGuard(res, "消毒批次", "消毒批次已关闭或版本冲突")
}

// MarkExpired 作业用：过期未关闭标记 expired；返回是否迁移。
func (r *disinfectionRepo) MarkExpired(ctx context.Context, id string) (bool, error) {
	res, err := r.db.ExecContext(ctx,
		`UPDATE disinfection_batches SET status='expired', version=version+1 WHERE id=? AND status='active'`, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (r *disinfectionRepo) OpenByBatch(ctx context.Context, batchID string) ([]domain.DisinfectionBatch, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+disinfectionCols+` FROM disinfection_batches WHERE batch_id = ? AND status = 'active' ORDER BY id`, batchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanDisinfections(rows)
}

func (r *disinfectionRepo) OpenByCage(ctx context.Context, cageID string) ([]domain.DisinfectionBatch, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+disinfectionCols+` FROM disinfection_batches
		 WHERE target_type = 'cage' AND target_id = ? AND status = 'active' ORDER BY id`, cageID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanDisinfections(rows)
}

func (r *disinfectionRepo) ListActivePastExpiry(ctx context.Context, now int64, limit int) ([]domain.DisinfectionBatch, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+disinfectionCols+` FROM disinfection_batches WHERE status='active' AND expires_at < ? ORDER BY id LIMIT ?`,
		now, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanDisinfections(rows)
}

// ListEquipmentExpiring 消毒即将到期的设备（active 且 expires_at 处于 [now, until]）。
func (r *disinfectionRepo) ListEquipmentExpiring(ctx context.Context, now, until int64) ([]domain.DisinfectionBatch, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+disinfectionCols+` FROM disinfection_batches
		 WHERE target_type = 'equipment' AND status = 'active' AND expires_at >= ? AND expires_at <= ?
		 ORDER BY expires_at, id`, now, until)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanDisinfections(rows)
}

func (r *disinfectionRepo) List(ctx context.Context, targetType, status string, p domain.Page) ([]domain.DisinfectionBatch, error) {
	where, args := pageClause(p.Cursor)
	base := `SELECT ` + disinfectionCols + ` FROM disinfection_batches WHERE 1=1`
	if targetType != "" {
		base += ` AND target_type = ?`
		args = append([]any{targetType}, args...)
	}
	if status != "" {
		base += ` AND status = ?`
		args = append(args, status)
	}
	rows, err := r.db.QueryContext(ctx, base+where+` ORDER BY id LIMIT ?`, append(args, p.Limit+1)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanDisinfections(rows)
}

func scanDisinfections(rows interface {
	Next() bool
	Scan(...any) error
	Err() error
}) ([]domain.DisinfectionBatch, error) {
	var out []domain.DisinfectionBatch
	for rows.Next() {
		d, err := scanDisinfection(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *d)
	}
	return out, rows.Err()
}

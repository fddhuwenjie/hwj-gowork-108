package sqlite

import (
	"context"
	"database/sql"

	"hwj-gowork-108/internal/domain"
)

type batchRepo struct{ db DBTX }

const batchCols = `id, farm_id, species, source, initial_quantity, status, registered_at, closed_at, close_reason, version`

func scanBatch(row interface{ Scan(...any) error }) (*domain.FishBatch, error) {
	var b domain.FishBatch
	var closed sql.NullInt64
	err := row.Scan(&b.ID, &b.FarmID, &b.Species, &b.Source, &b.InitialQuantity, &b.Status,
		&b.RegisteredAt, &closed, &b.CloseReason, &b.Version)
	if err != nil {
		return nil, notFoundOnNoRows(err, "鱼群批次")
	}
	b.ClosedAt = scanNullInt64(&closed)
	return &b, nil
}

func (r *batchRepo) Create(ctx context.Context, b *domain.FishBatch) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO fish_batches(`+batchCols+`) VALUES(?,?,?,?,?,?,?,?,?,?)`,
		b.ID, b.FarmID, b.Species, b.Source, b.InitialQuantity, b.Status, b.RegisteredAt,
		nullInt64(b.ClosedAt), b.CloseReason, b.Version)
	return err
}

func (r *batchRepo) Get(ctx context.Context, id string) (*domain.FishBatch, error) {
	return scanBatch(r.db.QueryRowContext(ctx, `SELECT `+batchCols+` FROM fish_batches WHERE id = ?`, id))
}

func (r *batchRepo) List(ctx context.Context, farmID, status string, p domain.Page) ([]domain.FishBatch, error) {
	where, args := pageClause(p.Cursor)
	base := `SELECT ` + batchCols + ` FROM fish_batches WHERE 1=1`
	if farmID != "" {
		base += ` AND farm_id = ?`
		args = append([]any{farmID}, args...)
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
	var out []domain.FishBatch
	for rows.Next() {
		var b domain.FishBatch
		var closed sql.NullInt64
		if err := rows.Scan(&b.ID, &b.FarmID, &b.Species, &b.Source, &b.InitialQuantity, &b.Status,
			&b.RegisteredAt, &closed, &b.CloseReason, &b.Version); err != nil {
			return nil, err
		}
		b.ClosedAt = scanNullInt64(&closed)
		out = append(out, b)
	}
	return out, rows.Err()
}

// UpdateStatus 乐观锁 + 状态迁移（from 为空则不校验旧状态）。
func (r *batchRepo) UpdateStatus(ctx context.Context, id, from, to string, version int, now int64) error {
	q := `UPDATE fish_batches SET status=?, version=version+1 WHERE id=? AND version=?`
	args := []any{to, id, version}
	if from != "" {
		q += ` AND status=?`
		args = append(args, from)
	}
	res, err := r.db.ExecContext(ctx, q, args...)
	if err != nil {
		return err
	}
	return stateGuard(res, "鱼群批次", "批次状态或版本不满足迁移条件")
}

// Close 注销批次（乐观锁版本控制；历史保留）。
func (r *batchRepo) Close(ctx context.Context, id string, version int, reason string, now int64) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE fish_batches SET status='closed', closed_at=?, close_reason=?, version=version+1
		 WHERE id=? AND version=? AND status != 'closed'`,
		now, reason, id, version)
	if err != nil {
		return err
	}
	return optimistic(res, "鱼群批次")
}

var annotationBoundaryState = struct {
	scope string
	stable bool
}{
	scope: "boundary",
	stable: true,
}

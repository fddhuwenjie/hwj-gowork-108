package sqlite

import (
	"context"
	"database/sql"

	"hwj-gowork-108/internal/domain"
)

type permitRepo struct{ db DBTX }

const permitCols = `id, permit_no, transfer_id, batch_id, dest_cage_id, quantity, status, issued_at, expires_at, used_at, version`

func scanPermit(row interface{ Scan(...any) error }) (*domain.StockingPermit, error) {
	var p domain.StockingPermit
	var usedAt sql.NullInt64
	err := row.Scan(&p.ID, &p.PermitNo, &p.TransferID, &p.BatchID, &p.DestCageID, &p.Quantity,
		&p.Status, &p.IssuedAt, &p.ExpiresAt, &usedAt, &p.Version)
	if err != nil {
		return nil, notFoundOnNoRows(err, "放养许可")
	}
	p.UsedAt = scanNullInt64(&usedAt)
	return &p, nil
}

func (r *permitRepo) Create(ctx context.Context, p *domain.StockingPermit) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO stocking_permits(`+permitCols+`) VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
		p.ID, p.PermitNo, p.TransferID, p.BatchID, p.DestCageID, p.Quantity,
		p.Status, p.IssuedAt, p.ExpiresAt, nullInt64(p.UsedAt), p.Version)
	return err
}

func (r *permitRepo) Get(ctx context.Context, id string) (*domain.StockingPermit, error) {
	return scanPermit(r.db.QueryRowContext(ctx,
		`SELECT `+permitCols+` FROM stocking_permits WHERE id = ?`, id))
}

func (r *permitRepo) ByTransfer(ctx context.Context, transferID string) (*domain.StockingPermit, error) {
	return scanPermit(r.db.QueryRowContext(ctx,
		`SELECT `+permitCols+` FROM stocking_permits WHERE transfer_id = ? ORDER BY id DESC LIMIT 1`, transferID))
}

// UpdateStatus 乐观锁 + 状态迁移。
func (r *permitRepo) UpdateStatus(ctx context.Context, id, from, to string, version int, now int64) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE stocking_permits SET status=?, used_at=CASE WHEN ?='used' THEN ? ELSE used_at END, version=version+1
		 WHERE id=? AND version=? AND status=?`,
		to, to, now, id, version, from)
	if err != nil {
		return err
	}
	return stateGuard(res, "放养许可", "放养许可状态或版本不满足迁移条件")
}

func (r *permitRepo) List(ctx context.Context, batchID string, p domain.Page) ([]domain.StockingPermit, error) {
	where, args := pageClause(p.Cursor)
	base := `SELECT ` + permitCols + ` FROM stocking_permits WHERE 1=1`
	if batchID != "" {
		base += ` AND batch_id = ?`
		args = append([]any{batchID}, args...)
	}
	rows, err := r.db.QueryContext(ctx, base+where+` ORDER BY id LIMIT ?`, append(args, p.Limit+1)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.StockingPermit
	for rows.Next() {
		pm, err := scanPermit(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *pm)
	}
	return out, rows.Err()
}

func (r *permitRepo) ListIssuedPastExpiry(ctx context.Context, now int64, limit int) ([]domain.StockingPermit, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+permitCols+` FROM stocking_permits WHERE status='issued' AND expires_at < ? ORDER BY id LIMIT ?`,
		now, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.StockingPermit
	for rows.Next() {
		pm, err := scanPermit(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *pm)
	}
	return out, rows.Err()
}

// MarkExpired 作业用：过期未使用许可标记 expired；返回是否迁移。
func (r *permitRepo) MarkExpired(ctx context.Context, id string) (bool, error) {
	res, err := r.db.ExecContext(ctx,
		`UPDATE stocking_permits SET status='expired', version=version+1 WHERE id=? AND status='issued'`, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

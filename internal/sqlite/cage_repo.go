package sqlite

import (
	"context"
	"database/sql"

	"hwj-gowork-108/internal/domain"
)

type cageRepo struct{ db DBTX }

const cageCols = `id, farm_id, sea_area_id, code, capacity, current_quantity, status, deployed_at, cleared_at, closed_at, created_at, version`

func scanCage(row interface{ Scan(...any) error }) (*domain.Cage, error) {
	var c domain.Cage
	var deployed, cleared, closed sql.NullInt64
	err := row.Scan(&c.ID, &c.FarmID, &c.SeaAreaID, &c.Code, &c.Capacity, &c.CurrentQuantity, &c.Status,
		&deployed, &cleared, &closed, &c.CreatedAt, &c.Version)
	if err != nil {
		return nil, notFoundOnNoRows(err, "网箱")
	}
	c.DeployedAt = scanNullInt64(&deployed)
	c.ClearedAt = scanNullInt64(&cleared)
	c.ClosedAt = scanNullInt64(&closed)
	return &c, nil
}

func (r *cageRepo) Create(ctx context.Context, c *domain.Cage) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO cages(`+cageCols+`) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		c.ID, c.FarmID, c.SeaAreaID, c.Code, c.Capacity, c.CurrentQuantity, c.Status,
		nullInt64(c.DeployedAt), nullInt64(c.ClearedAt), nullInt64(c.ClosedAt), c.CreatedAt, c.Version)
	return err
}

func (r *cageRepo) Get(ctx context.Context, id string) (*domain.Cage, error) {
	return scanCage(r.db.QueryRowContext(ctx, `SELECT `+cageCols+` FROM cages WHERE id = ?`, id))
}

func (r *cageRepo) List(ctx context.Context, seaAreaID string, p domain.Page) ([]domain.Cage, error) {
	where, args := pageClause(p.Cursor)
	base := `SELECT ` + cageCols + ` FROM cages WHERE 1=1`
	if seaAreaID != "" {
		base += ` AND sea_area_id = ?`
		args = append([]any{seaAreaID}, args...)
	}
	rows, err := r.db.QueryContext(ctx, base+where+` ORDER BY id LIMIT ?`, append(args, p.Limit+1)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Cage
	for rows.Next() {
		var c domain.Cage
		var deployed, cleared, closed sql.NullInt64
		if err := rows.Scan(&c.ID, &c.FarmID, &c.SeaAreaID, &c.Code, &c.Capacity, &c.CurrentQuantity, &c.Status,
			&deployed, &cleared, &closed, &c.CreatedAt, &c.Version); err != nil {
			return nil, err
		}
		c.DeployedAt = scanNullInt64(&deployed)
		c.ClearedAt = scanNullInt64(&cleared)
		c.ClosedAt = scanNullInt64(&closed)
		out = append(out, c)
	}
	return out, rows.Err()
}

// Update 乐观锁更新网箱（数量、状态与关键时间）。
func (r *cageRepo) Update(ctx context.Context, c *domain.Cage) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE cages SET current_quantity=?, status=?, deployed_at=?, cleared_at=?, closed_at=?, version=version+1
		 WHERE id=? AND version=?`,
		c.CurrentQuantity, c.Status, nullInt64(c.DeployedAt), nullInt64(c.ClearedAt), nullInt64(c.ClosedAt), c.ID, c.Version)
	if err != nil {
		return err
	}
	return optimistic(res, "网箱")
}

func (r *cageRepo) CountStockedBySeaArea(ctx context.Context, seaAreaID string) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM cages WHERE sea_area_id = ? AND status IN ('stocked','transferring')`, seaAreaID).Scan(&n)
	return n, err
}

type stockRepo struct{ db DBTX }

func scanStock(row interface{ Scan(...any) error }) (*domain.CageStock, error) {
	var s domain.CageStock
	var released sql.NullInt64
	err := row.Scan(&s.ID, &s.CageID, &s.BatchID, &s.Quantity, &s.StockedAt, &released)
	if err != nil {
		return nil, notFoundOnNoRows(err, "在箱库存")
	}
	s.ReleasedAt = scanNullInt64(&released)
	return &s, nil
}

func (r *stockRepo) Insert(ctx context.Context, s *domain.CageStock) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO cage_stock(id, cage_id, batch_id, quantity, stocked_at, released_at) VALUES(?,?,?,?,?,?)`,
		s.ID, s.CageID, s.BatchID, s.Quantity, s.StockedAt, nullInt64(s.ReleasedAt))
	return err
}

func (r *stockRepo) ActiveByBatch(ctx context.Context, batchID string) (*domain.CageStock, error) {
	return scanStock(r.db.QueryRowContext(ctx,
		`SELECT id, cage_id, batch_id, quantity, stocked_at, released_at FROM cage_stock WHERE batch_id = ? AND released_at IS NULL`, batchID))
}

func (r *stockRepo) ActiveByCageAndBatch(ctx context.Context, cageID, batchID string) (*domain.CageStock, error) {
	return scanStock(r.db.QueryRowContext(ctx,
		`SELECT id, cage_id, batch_id, quantity, stocked_at, released_at FROM cage_stock
		 WHERE cage_id = ? AND batch_id = ? AND released_at IS NULL`, cageID, batchID))
}

func (r *stockRepo) SumActiveByCage(ctx context.Context, cageID string) (int, error) {
	var n sql.NullInt64
	err := r.db.QueryRowContext(ctx,
		`SELECT SUM(quantity) FROM cage_stock WHERE cage_id = ? AND released_at IS NULL`, cageID).Scan(&n)
	if err != nil {
		return 0, err
	}
	return int(n.Int64), nil
}

// ReduceActive 扣减在箱数量；扣至 0 时整行释放（released_at 置位）。
func (r *stockRepo) ReduceActive(ctx context.Context, cageID, batchID string, quantity int, releasedAt int64) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE cage_stock SET quantity = quantity - ?,
			released_at = CASE WHEN quantity - ? <= 0 THEN ? ELSE released_at END
		 WHERE cage_id = ? AND batch_id = ? AND released_at IS NULL AND quantity - ? >= 0`,
		quantity, quantity, releasedAt, cageID, batchID, quantity)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// ReleaseAll 释放批次全部在箱记录。
func (r *stockRepo) ReleaseAll(ctx context.Context, cageID, batchID string, releasedAt int64) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE cage_stock SET released_at = ? WHERE cage_id = ? AND batch_id = ? AND released_at IS NULL`,
		releasedAt, cageID, batchID)
	return err
}

func (r *stockRepo) CountBatchesBySeaArea(ctx context.Context, seaAreaID string) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM cage_stock s JOIN cages c ON c.id = s.cage_id
		 WHERE c.sea_area_id = ? AND s.released_at IS NULL`, seaAreaID).Scan(&n)
	return n, err
}

// AuditCageMismatch 库存不守恒审计：网箱 current_quantity 与账本合计不符。
func (r *stockRepo) AuditCageMismatch(ctx context.Context) ([]domain.InventoryViolation, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT c.id, c.current_quantity, COALESCE(SUM(s.quantity), 0)
		 FROM cages c LEFT JOIN cage_stock s ON s.cage_id = c.id AND s.released_at IS NULL
		 WHERE c.status != 'closed'
		 GROUP BY c.id
		 HAVING c.current_quantity != COALESCE(SUM(s.quantity), 0)
		 ORDER BY c.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.InventoryViolation
	for rows.Next() {
		var id string
		var current, ledger int
		if err := rows.Scan(&id, &current, &ledger); err != nil {
			return nil, err
		}
		out = append(out, domain.InventoryViolation{
			Kind: "cage_mismatch", EntityID: id, Expected: ledger, Actual: current,
			Message: "网箱在箱数量与库存账本合计不一致",
		})
	}
	return out, rows.Err()
}

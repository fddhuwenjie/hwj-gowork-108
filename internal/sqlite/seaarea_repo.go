package sqlite

import (
	"context"

	"hwj-gowork-108/internal/domain"
)

type seaAreaRepo struct{ db DBTX }

const seaAreaCols = `id, code, name, depth_m, current_speed, risk_level, status, created_at, updated_at, version`

func (r *seaAreaRepo) scan(row interface{ Scan(...any) error }) (*domain.SeaArea, error) {
	var a domain.SeaArea
	err := row.Scan(&a.ID, &a.Code, &a.Name, &a.DepthM, &a.CurrentSpeed, &a.RiskLevel, &a.Status, &a.CreatedAt, &a.UpdatedAt, &a.Version)
	if err != nil {
		return nil, notFoundOnNoRows(err, "海域")
	}
	return &a, nil
}

func (r *seaAreaRepo) Create(ctx context.Context, a *domain.SeaArea) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO sea_areas(`+seaAreaCols+`) VALUES(?,?,?,?,?,?,?,?,?,?)`,
		a.ID, a.Code, a.Name, a.DepthM, a.CurrentSpeed, a.RiskLevel, a.Status, a.CreatedAt, a.UpdatedAt, a.Version)
	return err
}

func (r *seaAreaRepo) Get(ctx context.Context, id string) (*domain.SeaArea, error) {
	return r.scan(r.db.QueryRowContext(ctx, `SELECT `+seaAreaCols+` FROM sea_areas WHERE id = ?`, id))
}

func (r *seaAreaRepo) List(ctx context.Context, p domain.Page) ([]domain.SeaArea, error) {
	where, args := pageClause(p.Cursor)
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+seaAreaCols+` FROM sea_areas WHERE 1=1`+where+` ORDER BY id LIMIT ?`,
		append(args, p.Limit+1)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.SeaArea
	for rows.Next() {
		var a domain.SeaArea
		if err := rows.Scan(&a.ID, &a.Code, &a.Name, &a.DepthM, &a.CurrentSpeed, &a.RiskLevel, &a.Status, &a.CreatedAt, &a.UpdatedAt, &a.Version); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *seaAreaRepo) ListAll(ctx context.Context) ([]domain.SeaArea, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT `+seaAreaCols+` FROM sea_areas ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.SeaArea
	for rows.Next() {
		var a domain.SeaArea
		if err := rows.Scan(&a.ID, &a.Code, &a.Name, &a.DepthM, &a.CurrentSpeed, &a.RiskLevel, &a.Status, &a.CreatedAt, &a.UpdatedAt, &a.Version); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// UpdateRisk 乐观锁更新风险等级。
func (r *seaAreaRepo) UpdateRisk(ctx context.Context, id, level string, version int, now int64) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE sea_areas SET risk_level=?, updated_at=?, version=version+1 WHERE id=? AND version=?`,
		level, now, id, version)
	if err != nil {
		return err
	}
	return optimistic(res, "海域")
}

type riskZoneRepo struct{ db DBTX }

func (r *riskZoneRepo) Create(ctx context.Context, z *domain.RiskZone) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO risk_zones(id, sea_area_id, name, risk_level, reason, status, created_at, version) VALUES(?,?,?,?,?,?,?,?)`,
		z.ID, z.SeaAreaID, z.Name, z.RiskLevel, z.Reason, z.Status, z.CreatedAt, z.Version)
	return err
}

func (r *riskZoneRepo) ListBySeaArea(ctx context.Context, seaAreaID string, p domain.Page) ([]domain.RiskZone, error) {
	where, args := pageClause(p.Cursor)
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, sea_area_id, name, risk_level, reason, status, created_at, version
		 FROM risk_zones WHERE sea_area_id = ?`+where+` ORDER BY id LIMIT ?`,
		append(append([]any{seaAreaID}, args...), p.Limit+1)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.RiskZone
	for rows.Next() {
		var z domain.RiskZone
		if err := rows.Scan(&z.ID, &z.SeaAreaID, &z.Name, &z.RiskLevel, &z.Reason, &z.Status, &z.CreatedAt, &z.Version); err != nil {
			return nil, err
		}
		out = append(out, z)
	}
	return out, rows.Err()
}

func (r *riskZoneRepo) CountActiveBySeaArea(ctx context.Context, seaAreaID string) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM risk_zones WHERE sea_area_id = ? AND status = 'active'`, seaAreaID).Scan(&n)
	return n, err
}

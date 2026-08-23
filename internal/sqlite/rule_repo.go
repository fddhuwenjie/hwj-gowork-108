package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"

	"hwj-gowork-108/internal/domain"
)

type ruleRepo struct{ db DBTX }

const ruleCols = `id, code, version_no, status, min_dissolved_oxygen, max_ammonia, max_nitrite,
	min_ph, max_ph, max_turbidity, pathogens, effective_from, created_at, version`

func scanRule(row interface{ Scan(...any) error }) (*domain.RuleVersion, error) {
	var rv domain.RuleVersion
	var pathogens string
	var eff sql.NullInt64
	err := row.Scan(&rv.ID, &rv.Code, &rv.VersionNo, &rv.Status, &rv.MinDissolvedOxygen, &rv.MaxAmmonia,
		&rv.MaxNitrite, &rv.MinPH, &rv.MaxPH, &rv.MaxTurbidity, &pathogens, &eff, &rv.CreatedAt, &rv.Version)
	if err != nil {
		return nil, notFoundOnNoRows(err, "判定规则版本")
	}
	if err := json.Unmarshal([]byte(pathogens), &rv.Pathogens); err != nil {
		return nil, err
	}
	if eff.Valid {
		rv.EffectiveFrom = eff.Int64
	}
	return &rv, nil
}

func (r *ruleRepo) Create(ctx context.Context, rv *domain.RuleVersion) error {
	pathogens, err := json.Marshal(rv.Pathogens)
	if err != nil {
		return err
	}
	var eff any
	if rv.EffectiveFrom > 0 {
		eff = rv.EffectiveFrom
	}
	_, err = r.db.ExecContext(ctx,
		`INSERT INTO rule_versions(`+ruleCols+`) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		rv.ID, rv.Code, rv.VersionNo, rv.Status, rv.MinDissolvedOxygen, rv.MaxAmmonia, rv.MaxNitrite,
		rv.MinPH, rv.MaxPH, rv.MaxTurbidity, string(pathogens), eff, rv.CreatedAt, rv.Version)
	return err
}

func (r *ruleRepo) Get(ctx context.Context, id string) (*domain.RuleVersion, error) {
	return scanRule(r.db.QueryRowContext(ctx, `SELECT `+ruleCols+` FROM rule_versions WHERE id = ?`, id))
}

func (r *ruleRepo) ActiveByCode(ctx context.Context, code string) (*domain.RuleVersion, error) {
	return scanRule(r.db.QueryRowContext(ctx,
		`SELECT `+ruleCols+` FROM rule_versions WHERE code = ? AND status = 'active'`, code))
}

func (r *ruleRepo) NextVersionNo(ctx context.Context, code string) (int, error) {
	var n sql.NullInt64
	if err := r.db.QueryRowContext(ctx,
		`SELECT MAX(version_no) FROM rule_versions WHERE code = ?`, code).Scan(&n); err != nil {
		return 0, err
	}
	return int(n.Int64) + 1, nil
}

// Activate 在事务内启用指定版本并退役同编码其他版本。
func (r *ruleRepo) Activate(ctx context.Context, id string, now int64) error {
	rv, err := r.Get(ctx, id)
	if err != nil {
		return err
	}
	if err := domain.RuleTransitions.Check("判定规则版本", rv.Status, domain.RuleActive); err != nil {
		return err
	}
	if _, err := r.db.ExecContext(ctx,
		`UPDATE rule_versions SET status='retired', version=version+1 WHERE code=? AND status='active'`, rv.Code); err != nil {
		return err
	}
	if _, err := r.db.ExecContext(ctx,
		`UPDATE rule_versions SET status='active', effective_from=?, version=version+1 WHERE id=?`, now, id); err != nil {
		return err
	}
	return nil
}

func (r *ruleRepo) List(ctx context.Context, code string, p domain.Page) ([]domain.RuleVersion, error) {
	where, args := pageClause(p.Cursor)
	base := `SELECT ` + ruleCols + ` FROM rule_versions WHERE 1=1`
	if code != "" {
		base += ` AND code = ?`
		args = append([]any{code}, args...)
	}
	rows, err := r.db.QueryContext(ctx, base+where+` ORDER BY id LIMIT ?`, append(args, p.Limit+1)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.RuleVersion
	for rows.Next() {
		rv, err := scanRule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *rv)
	}
	return out, rows.Err()
}

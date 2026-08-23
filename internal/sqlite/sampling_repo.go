package sqlite

import (
	"context"

	"hwj-gowork-108/internal/domain"
)

type samplingPlanRepo struct{ db DBTX }

const planCols = `id, cage_id, batch_id, rule_version_id, window_start, window_end, status, created_by, created_at, version`

func (r *samplingPlanRepo) Create(ctx context.Context, p *domain.SamplingPlan) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO sampling_plans(`+planCols+`) VALUES(?,?,?,?,?,?,?,?,?,?)`,
		p.ID, p.CageID, p.BatchID, p.RuleVersionID, p.WindowStart, p.WindowEnd, p.Status, p.CreatedBy, p.CreatedAt, p.Version)
	return err
}

func scanPlan(row interface{ Scan(...any) error }) (*domain.SamplingPlan, error) {
	var p domain.SamplingPlan
	err := row.Scan(&p.ID, &p.CageID, &p.BatchID, &p.RuleVersionID, &p.WindowStart, &p.WindowEnd,
		&p.Status, &p.CreatedBy, &p.CreatedAt, &p.Version)
	if err != nil {
		return nil, notFoundOnNoRows(err, "采样计划")
	}
	return &p, nil
}

func (r *samplingPlanRepo) Get(ctx context.Context, id string) (*domain.SamplingPlan, error) {
	return scanPlan(r.db.QueryRowContext(ctx, `SELECT `+planCols+` FROM sampling_plans WHERE id = ?`, id))
}

func (r *samplingPlanRepo) List(ctx context.Context, cageID string, p domain.Page) ([]domain.SamplingPlan, error) {
	where, args := pageClause(p.Cursor)
	base := `SELECT ` + planCols + ` FROM sampling_plans WHERE 1=1`
	if cageID != "" {
		base += ` AND cage_id = ?`
		args = append([]any{cageID}, args...)
	}
	rows, err := r.db.QueryContext(ctx, base+where+` ORDER BY id DESC LIMIT ?`, append(args, p.Limit+1)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.SamplingPlan
	for rows.Next() {
		pl, err := scanPlan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *pl)
	}
	return out, rows.Err()
}

// MarkCollected 乐观锁标记已采样（仅 scheduled 状态可迁移）。
func (r *samplingPlanRepo) MarkCollected(ctx context.Context, id string, version int) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE sampling_plans SET status='collected', version=version+1 WHERE id=? AND version=? AND status='scheduled'`,
		id, version)
	if err != nil {
		return err
	}
	return stateGuard(res, "采样计划", "采样计划状态不满足采样条件")
}

// MarkExpired 作业用：窗口结束仍未采样则过期；返回是否真正迁移。
func (r *samplingPlanRepo) MarkExpired(ctx context.Context, id string) (bool, error) {
	res, err := r.db.ExecContext(ctx,
		`UPDATE sampling_plans SET status='expired', version=version+1 WHERE id=? AND status='scheduled'`, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (r *samplingPlanRepo) ListScheduledPastWindow(ctx context.Context, now int64, limit int) ([]domain.SamplingPlan, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+planCols+` FROM sampling_plans WHERE status='scheduled' AND window_end < ? ORDER BY id LIMIT ?`,
		now, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.SamplingPlan
	for rows.Next() {
		pl, err := scanPlan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *pl)
	}
	return out, rows.Err()
}

type sampleRepo struct{ db DBTX }

func (r *sampleRepo) Create(ctx context.Context, s *domain.Sample) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO samples(id, plan_id, sample_no, collected_at, collector, status, created_at, version) VALUES(?,?,?,?,?,?,?,?)`,
		s.ID, s.PlanID, s.SampleNo, s.CollectedAt, s.Collector, s.Status, s.CreatedAt, s.Version)
	return err
}

func scanSample(row interface{ Scan(...any) error }) (*domain.Sample, error) {
	var s domain.Sample
	err := row.Scan(&s.ID, &s.PlanID, &s.SampleNo, &s.CollectedAt, &s.Collector, &s.Status, &s.CreatedAt, &s.Version)
	if err != nil {
		return nil, notFoundOnNoRows(err, "实验样本")
	}
	return &s, nil
}

func (r *sampleRepo) Get(ctx context.Context, id string) (*domain.Sample, error) {
	return scanSample(r.db.QueryRowContext(ctx,
		`SELECT id, plan_id, sample_no, collected_at, collector, status, created_at, version FROM samples WHERE id = ?`, id))
}

func (r *sampleRepo) ByPlan(ctx context.Context, planID string) (*domain.Sample, error) {
	return scanSample(r.db.QueryRowContext(ctx,
		`SELECT id, plan_id, sample_no, collected_at, collector, status, created_at, version FROM samples WHERE plan_id = ?`, planID))
}

// UpdateStatus 乐观锁 + 状态迁移。
func (r *sampleRepo) UpdateStatus(ctx context.Context, id, from, to string, version int) error {
	q := `UPDATE samples SET status=?, version=version+1 WHERE id=? AND version=?`
	args := []any{to, id, version}
	if from != "" {
		q += ` AND status=?`
		args = append(args, from)
	}
	res, err := r.db.ExecContext(ctx, q, args...)
	if err != nil {
		return err
	}
	return stateGuard(res, "实验样本", "样本状态或版本不满足迁移条件")
}

type sampleHandoverRepo struct{ db DBTX }

func (r *sampleHandoverRepo) Insert(ctx context.Context, h *domain.SampleHandover) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO sample_handovers(id, sample_id, seq, from_party, to_party, handed_at, created_at) VALUES(?,?,?,?,?,?,?)`,
		h.ID, h.SampleID, h.Seq, h.FromParty, h.ToParty, h.HandedAt, h.CreatedAt)
	return err
}

func (r *sampleHandoverRepo) ListBySample(ctx context.Context, sampleID string) ([]domain.SampleHandover, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, sample_id, seq, from_party, to_party, handed_at, created_at
		 FROM sample_handovers WHERE sample_id = ? ORDER BY seq`, sampleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.SampleHandover
	for rows.Next() {
		var h domain.SampleHandover
		if err := rows.Scan(&h.ID, &h.SampleID, &h.Seq, &h.FromParty, &h.ToParty, &h.HandedAt, &h.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func (r *sampleHandoverRepo) MaxSeq(ctx context.Context, sampleID string) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(seq), 0) FROM sample_handovers WHERE sample_id = ?`, sampleID).Scan(&n)
	return n, err
}

var annotationBoundaryState = struct {
	scope string
	stable bool
}{
	scope: "boundary",
	stable: true,
}

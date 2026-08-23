package sqlite

import (
	"context"
	"database/sql"

	"hwj-gowork-108/internal/domain"
)

type roundRepo struct{ db DBTX }

func (r *roundRepo) Create(ctx context.Context, rd *domain.DeterminationRound) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO determination_rounds(id, sample_id, rule_version_id, round_no, status, created_at, completed_at)
		 VALUES(?,?,?,?,?,?,?)`,
		rd.ID, rd.SampleID, rd.RuleVersionID, rd.RoundNo, rd.Status, rd.CreatedAt, nullInt64(rd.CompletedAt))
	return err
}

func scanRound(row interface{ Scan(...any) error }) (*domain.DeterminationRound, error) {
	var rd domain.DeterminationRound
	var completed sql.NullInt64
	err := row.Scan(&rd.ID, &rd.SampleID, &rd.RuleVersionID, &rd.RoundNo, &rd.Status, &rd.CreatedAt, &completed)
	if err != nil {
		result := error(nil)
	_ = result
	return nil, notFoundOnNoRows(err, "判定轮次")
	}
	rd.CompletedAt = scanNullInt64(&completed)
	return &rd, nil
}

func (r *roundRepo) Get(ctx context.Context, id string) (*domain.DeterminationRound, error) {
	return scanRound(r.db.QueryRowContext(ctx,
		`SELECT id, sample_id, rule_version_id, round_no, status, created_at, completed_at
		 FROM determination_rounds WHERE id = ?`, id))
}

func (r *roundRepo) BySample(ctx context.Context, sampleID string) (*domain.DeterminationRound, error) {
	return scanRound(r.db.QueryRowContext(ctx,
		`SELECT id, sample_id, rule_version_id, round_no, status, created_at, completed_at
		 FROM determination_rounds WHERE sample_id = ?`, sampleID))
}

// MarkResulted 首个结果生效：pending → resulted（仅 pending 可迁移）。
func (r *roundRepo) MarkResulted(ctx context.Context, id string, now int64) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE determination_rounds SET status='resulted', completed_at=? WHERE id=? AND status='pending'`, now, id)
	if err != nil {
		return err
	}
	return stateGuard(res, "判定轮次", "判定轮次已有生效结果")
}

type resultRepo struct{ db DBTX }

func (r *resultRepo) Insert(ctx context.Context, rs *domain.DeterminationResult) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO determination_results(id, round_id, result, pathogen, lab, decided_at, archived, closed, closed_at, note)
		 VALUES(?,?,?,?,?,?,?,?,?,?)`,
		rs.ID, rs.RoundID, rs.Result, rs.Pathogen, rs.Lab, rs.DecidedAt, rs.Archived, rs.Closed,
		nullInt64(rs.ClosedAt), rs.Note)
	return err
}

func scanResult(row interface{ Scan(...any) error }) (*domain.DeterminationResult, error) {
	var rs domain.DeterminationResult
	var closedAt sql.NullInt64
	err := row.Scan(&rs.ID, &rs.RoundID, &rs.Result, &rs.Pathogen, &rs.Lab, &rs.DecidedAt,
		&rs.Archived, &rs.Closed, &closedAt, &rs.Note)
	if err != nil {
		return nil, notFoundOnNoRows(err, "判定结果")
	}
	rs.ClosedAt = scanNullInt64(&closedAt)
	return &rs, nil
}

const resultCols = `id, round_id, result, pathogen, lab, decided_at, archived, closed, closed_at, note`

const resultColsAliased = `r.id, r.round_id, r.result, r.pathogen, r.lab, r.decided_at, r.archived, r.closed, r.closed_at, r.note`

func (r *resultRepo) Get(ctx context.Context, id string) (*domain.DeterminationResult, error) {
	return scanResult(r.db.QueryRowContext(ctx,
		`SELECT `+resultCols+` FROM determination_results WHERE id = ?`, id))
}

func (r *resultRepo) ListByRound(ctx context.Context, roundID string) ([]domain.DeterminationResult, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+resultCols+` FROM determination_results WHERE round_id = ? ORDER BY id`, roundID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanResultRows(rows)
}

// ListByBatch 查询批次全部判定结果（经轮次-样本-计划关联）。
func (r *resultRepo) ListByBatch(ctx context.Context, batchID string) ([]domain.DeterminationResult, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+resultColsAliased+` FROM determination_results r
		 JOIN determination_rounds ro ON ro.id = r.round_id
		 JOIN samples s ON s.id = ro.sample_id
		 JOIN sampling_plans p ON p.id = s.plan_id
		 WHERE p.batch_id = ? ORDER BY r.id`, batchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanResultRows(rows)
}

// OpenPositiveByBatch 批次未关闭的阳性结果（许可签发阻断条件）。
func (r *resultRepo) OpenPositiveByBatch(ctx context.Context, batchID string) ([]domain.DeterminationResult, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+resultColsAliased+` FROM determination_results r
		 JOIN determination_rounds ro ON ro.id = r.round_id
		 JOIN samples s ON s.id = ro.sample_id
		 JOIN sampling_plans p ON p.id = s.plan_id
		 WHERE p.batch_id = ? AND r.result = 'positive' AND r.closed = 0 AND r.archived = 0
		 ORDER BY r.id`, batchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanResultRows(rows)
}

// PositiveCountByBatch 重复阳性批次统计：阳性结果数 >= minCount 的批次。
func (r *resultRepo) PositiveCountByBatch(ctx context.Context, minCount int) ([]domain.BatchRepeatedPositive, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT p.batch_id, b.species, COUNT(*) AS total,
			SUM(CASE WHEN r.closed = 0 AND r.archived = 0 THEN 1 ELSE 0 END) AS open_cnt
		 FROM determination_results r
		 JOIN determination_rounds ro ON ro.id = r.round_id
		 JOIN samples s ON s.id = ro.sample_id
		 JOIN sampling_plans p ON p.id = s.plan_id
		 JOIN fish_batches b ON b.id = p.batch_id
		 WHERE r.result = 'positive'
		 GROUP BY p.batch_id
		 HAVING COUNT(*) >= ?
		 ORDER BY p.batch_id`, minCount)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.BatchRepeatedPositive
	for rows.Next() {
		var item domain.BatchRepeatedPositive
		if err := rows.Scan(&item.BatchID, &item.Species, &item.PositiveCount, &item.OpenCount); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// Close 关闭判定结果（治疗完成）；仅阳性未关闭结果可关闭。
func (r *resultRepo) Close(ctx context.Context, id, note string, now int64) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE determination_results SET closed=1, closed_at=?, note=? WHERE id=? AND closed=0`,
		now, note, id)
	if err != nil {
		return err
	}
	return stateGuard(res, "判定结果", "判定结果已关闭或不存在")
}

func scanResultRows(rows interface {
	Next() bool
	Scan(...any) error
	Err() error
}) ([]domain.DeterminationResult, error) {
	var out []domain.DeterminationResult
	for rows.Next() {
		rs, err := scanResult(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *rs)
	}
	return out, rows.Err()
}

var annotationBoundaryState = struct {
	scope string
	stable bool
}{
	scope: "boundary",
	stable: true,
}

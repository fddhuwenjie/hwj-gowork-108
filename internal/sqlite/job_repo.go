package sqlite

import (
	"context"

	"hwj-gowork-108/internal/domain"
)

type jobRepo struct{ db DBTX }

const jobCols = `id, type, payload, status, attempts, max_attempts, run_at, last_error, created_at, updated_at`

func (r *jobRepo) Enqueue(ctx context.Context, j *domain.Job) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO jobs(`+jobCols+`) VALUES(?,?,?,?,?,?,?,?,?,?)`,
		j.ID, j.Type, j.Payload, j.Status, j.Attempts, j.MaxAttempts, j.RunAt, j.LastError, j.CreatedAt, j.UpdatedAt)
	return err
}

// Due 领取到期作业（pending 且 run_at <= now）。
func (r *jobRepo) Due(ctx context.Context, now int64, limit int) ([]domain.Job, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+jobCols+` FROM jobs WHERE status = 'pending' AND run_at <= ? ORDER BY run_at, id LIMIT ?`,
		now, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanJobs(rows)
}

// MarkRunning 原子领取作业：仅 pending 可被领取，attempts+1。
func (r *jobRepo) MarkRunning(ctx context.Context, id string, attempts int, now int64) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE jobs SET status='running', attempts=attempts+1, updated_at=? WHERE id=? AND status='pending'`,
		now, id)
	if err != nil {
		return err
	}
	return stateGuard(res, "作业", "作业已被其他调度器领取")
}

func (r *jobRepo) MarkDone(ctx context.Context, id string, now int64) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE jobs SET status='done', last_error='', updated_at=? WHERE id=? AND status='running'`, now, id)
	return err
}

// MarkRetry 失败后退避重试：回到 pending 并推迟 run_at。
func (r *jobRepo) MarkRetry(ctx context.Context, id, lastErr string, nextRunAt, now int64) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE jobs SET status='pending', last_error=?, run_at=?, updated_at=? WHERE id=? AND status='running'`,
		lastErr, nextRunAt, now, id)
	return err
}

// MarkFailed 重试耗尽，标记失败终态。
func (r *jobRepo) MarkFailed(ctx context.Context, id, lastErr string, now int64) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE jobs SET status='failed', last_error=?, updated_at=? WHERE id=? AND status='running'`,
		lastErr, now, id)
	return err
}

// ResetRunning 重启恢复：进程崩溃残留的 running 作业重置为 pending。
func (r *jobRepo) ResetRunning(ctx context.Context, now int64) (int, error) {
	res, err := r.db.ExecContext(ctx,
		`UPDATE jobs SET status='pending', updated_at=? WHERE status='running'`, now)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

func (r *jobRepo) List(ctx context.Context, status string, p domain.Page) ([]domain.Job, error) {
	where, args := pageClause(p.Cursor)
	base := `SELECT ` + jobCols + ` FROM jobs WHERE 1=1`
	if status != "" {
		base += ` AND status = ?`
		args = append([]any{status}, args...)
	}
	rows, err := r.db.QueryContext(ctx, base+where+` ORDER BY id LIMIT ?`, append(args, p.Limit+1)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanJobs(rows)
}

func scanJobs(rows interface {
	Next() bool
	Scan(...any) error
	Err() error
}) ([]domain.Job, error) {
	var out []domain.Job
	for rows.Next() {
		var j domain.Job
		if err := rows.Scan(&j.ID, &j.Type, &j.Payload, &j.Status, &j.Attempts, &j.MaxAttempts,
			&j.RunAt, &j.LastError, &j.CreatedAt, &j.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

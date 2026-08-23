package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"hwj-gowork-108/internal/repo"
)

// DBTX 抽象 *sql.DB 与 *sql.Tx 的公共接口。
type DBTX interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Store 仓储工厂 + 事务管理器，实现 repo.UnitOfWork。
type Store struct {
	db *sql.DB
}

// NewStore 创建 Store。
func NewStore(db *sql.DB) *Store { return &Store{db: db} }

// DB 返回底层连接（健康检查用）。
func (s *Store) DB() *sql.DB { return s.db }

// NewRepos 在给定 DBTX（连接或事务）上构造全部仓储。
func NewRepos(db DBTX) *repo.Repos {
	return &repo.Repos{
		Farms:            &farmRepo{db: db},
		SeaAreas:         &seaAreaRepo{db: db},
		RiskZones:        &riskZoneRepo{db: db},
		Cages:            &cageRepo{db: db},
		Stocks:           &stockRepo{db: db},
		Batches:          &batchRepo{db: db},
		Feedings:         &feedingRepo{db: db},
		Sensors:          &sensorRepo{db: db},
		Readings:         &readingRepo{db: db},
		Rules:            &ruleRepo{db: db},
		SamplingPlans:    &samplingPlanRepo{db: db},
		Samples:          &sampleRepo{db: db},
		SampleHandovers:  &sampleHandoverRepo{db: db},
		Rounds:           &roundRepo{db: db},
		Results:          &resultRepo{db: db},
		QuarantineZones:  &quarantineZoneRepo{db: db},
		Quarantines:      &quarantineRepo{db: db},
		Disinfections:    &disinfectionRepo{db: db},
		Transfers:        &transferRepo{db: db},
		TransferHandover: &transferHandoverRepo{db: db},
		Permits:          &permitRepo{db: db},
		Audit:            &auditRepo{db: db},
		Idempotency:      &idempotencyRepo{db: db},
		Jobs:             &jobRepo{db: db},
	}
}

// Within 在真实 SQLite 写事务中执行 fn：
// fn 返回错误或发生 panic 时完整回滚，否则提交。
func (s *Store) Within(ctx context.Context, fn func(ctx context.Context, r *repo.Repos) error) (err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("开启事务失败: %w", err)
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback()
			panic(p)
		}
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	if err = fn(ctx, NewRepos(tx)); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("提交事务失败: %w", err)
	}
	return nil
}

// Read 在只读上下文中执行 fn（不开启写事务）。
func (s *Store) Read(ctx context.Context, fn func(ctx context.Context, r *repo.Repos) error) error {
	return fn(ctx, NewRepos(s.db))
}

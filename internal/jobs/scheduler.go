// Package jobs 实现可重启恢复的持久化作业调度：
// 作业持久化于 SQLite，进程重启后残留的 running 作业重置为 pending 恢复执行，
// 失败作业按指数退避重试直至达到最大次数。
package jobs

import (
	"context"
	"time"

	"log/slog"

	"hwj-gowork-108/internal/apperr"
	"hwj-gowork-108/internal/clock"
	"hwj-gowork-108/internal/domain"
	"hwj-gowork-108/internal/repo"
)

// Handler 作业处理器，在写事务中执行；payload 为 JSON 字符串。
type Handler func(ctx context.Context, r *repo.Repos, payload string) error

// Scheduler 作业调度器。
type Scheduler struct {
	uow       repo.UnitOfWork
	clock     clock.Clock
	log       *slog.Logger
	interval  time.Duration
	handlers  map[string]Handler
	batchSize int
}

// NewScheduler 创建调度器。
func NewScheduler(uow repo.UnitOfWork, c clock.Clock, log *slog.Logger, interval time.Duration, handlers map[string]Handler) *Scheduler {
	return &Scheduler{uow: uow, clock: c, log: log, interval: interval, handlers: handlers, batchSize: 20}
}

// Start 启动调度循环：先执行重启恢复，再按周期处理到期作业，直到 ctx 取消。
func (s *Scheduler) Start(ctx context.Context) {
	if err := s.RecoverRunning(ctx); err != nil {
		s.log.Error("作业恢复失败", "error", err)
	}
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if _, err := s.RunDue(ctx); err != nil {
				s.log.Error("作业轮询失败", "error", err)
			}
		}
	}
}

// RecoverRunning 重启恢复：残留 running 作业重置为 pending。
func (s *Scheduler) RecoverRunning(ctx context.Context) error {
	var reset int
	err := s.uow.Within(ctx, func(ctx context.Context, r *repo.Repos) error {
		var err error
		reset, err = r.Jobs.ResetRunning(ctx, s.nowMs())
		return err
	})
	if reset > 0 {
		s.log.Info("重启恢复作业", "reset", reset)
	}
	return err
}

// RunDue 处理一批到期作业，返回处理数量（供测试与调度循环使用）。
func (s *Scheduler) RunDue(ctx context.Context) (int, error) {
	var due []domain.Job
	err := s.uow.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		var err error
		due, err = r.Jobs.Due(ctx, s.nowMs(), s.batchSize)
		return err
	})
	if err != nil {
		return 0, err
	}
	for _, job := range due {
		s.execute(ctx, job)
	}
	return len(due), nil
}

// execute 领取并执行单个作业。
func (s *Scheduler) execute(ctx context.Context, job domain.Job) {
	// 原子领取（仅 pending 可领取）
	err := s.uow.Within(ctx, func(ctx context.Context, r *repo.Repos) error {
		return r.Jobs.MarkRunning(ctx, job.ID, job.Attempts, s.nowMs())
	})
	if err != nil {
		return // 已被领取或状态已变化
	}
	handler, ok := s.handlers[job.Type]
	if !ok {
		s.finish(ctx, job, apperr.BadRequest("未知作业类型: "+job.Type))
		return
	}
	runErr := s.uow.Within(ctx, func(ctx context.Context, r *repo.Repos) error {
		return handler(ctx, r, job.Payload)
	})
	s.finish(ctx, job, runErr)
}

// finish 根据执行结果收尾：成功 done；失败按退避重试或转 failed。
func (s *Scheduler) finish(ctx context.Context, job domain.Job, runErr error) {
	now := s.nowMs()
	if runErr == nil {
		if err := s.uow.Within(ctx, func(ctx context.Context, r *repo.Repos) error {
			return r.Jobs.MarkDone(ctx, job.ID, now)
		}); err != nil {
			s.log.Error("作业收尾失败", "job", job.ID, "error", err)
		}
		s.log.Info("作业完成", "job", job.ID, "type", job.Type)
		return
	}
	s.log.Warn("作业执行失败", "job", job.ID, "type", job.Type, "attempts", job.Attempts+1, "error", runErr)
	attempts := job.Attempts + 1
	if attempts >= job.MaxAttempts {
		if err := s.uow.Within(ctx, func(ctx context.Context, r *repo.Repos) error {
			return r.Jobs.MarkFailed(ctx, job.ID, runErr.Error(), now)
		}); err != nil {
			s.log.Error("作业失败标记失败", "job", job.ID, "error", err)
		}
		return
	}
	next := NextBackoff(attempts, s.interval, now)
	if err := s.uow.Within(ctx, func(ctx context.Context, r *repo.Repos) error {
		return r.Jobs.MarkRetry(ctx, job.ID, runErr.Error(), next, now)
	}); err != nil {
		s.log.Error("作业重试标记失败", "job", job.ID, "error", err)
	}
}

func (s *Scheduler) nowMs() int64 { return s.clock.Now().UnixMilli() }

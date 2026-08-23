// Package service 承载全部业务规则：状态机校验、不变式守护、
// 幂等、乐观锁、库存守恒、版本冻结与事务边界。
package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"hwj-gowork-108/internal/apperr"
	"hwj-gowork-108/internal/audit"
	"hwj-gowork-108/internal/clock"
	"hwj-gowork-108/internal/domain"
	"hwj-gowork-108/internal/repo"
)

// Base 服务公共依赖：工作单元、可注入时钟、审计记录器。
type Base struct {
	UoW   repo.UnitOfWork
	Clock clock.Clock
	Audit audit.Recorder
}

// now 返回当前 Unix 毫秒。
func (b Base) now() int64 { return b.Clock.Now().UnixMilli() }

// hashRequest 计算幂等请求载荷的指纹，防止同键不同载荷。
func hashRequest(v any) string {
	body, _ := json.Marshal(v)
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

// idemReplay 命中幂等键时返回已保存的响应。
// replay=true 表示命中；同键不同载荷返回 409。
func idemReplay(ctx context.Context, r *repo.Repos, scope, key, reqHash string, out any) (bool, error) {
	if key == "" {
		return false, nil
	}
	_, savedHash, resp, found, err := r.Idempotency.Get(ctx, scope, key)
	if err != nil {
		return false, err
	}
	if !found {
		return false, nil
	}
	if savedHash != reqHash {
		return false, apperr.IdempotencyConflict()
	}
	if err := json.Unmarshal(resp, out); err != nil {
		return false, err
	}
	return true, nil
}

// idemSave 在事务内保存幂等响应。
func idemSave(ctx context.Context, r *repo.Repos, scope, key, reqHash string, status int, resp any) error {
	if key == "" {
		return nil
	}
	body, err := json.Marshal(resp)
	if err != nil {
		return err
	}
	return r.Idempotency.Save(ctx, scope, key, reqHash, status, body)
}

// idemCheck 只读检查幂等键是否已存在；命中时把已保存响应反序列化到 out。
func (b Base) idemCheck(ctx context.Context, scope, key, reqHash string, out any) (bool, error) {
	if key == "" {
		return false, nil
	}
	hit := false
	err := b.UoW.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		var err error
		hit, err = idemReplay(ctx, r, scope, key, reqHash, out)
		return err
	})
	return hit, err
}

// enqueueJob 在事务内入队持久化作业（runAt 为 Unix 毫秒）。
func enqueueJob(ctx context.Context, r *repo.Repos, typ string, payload any, runAt int64, now int64) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return r.Jobs.Enqueue(ctx, &domain.Job{
		ID: domain.NewID(), Type: typ, Payload: string(body),
		Status: domain.JobPending, Attempts: 0, MaxAttempts: 5,
		RunAt: runAt, CreatedAt: now, UpdatedAt: now,
	})
}

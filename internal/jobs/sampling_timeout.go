package jobs

import (
	"context"
	"encoding/json"

	"hwj-gowork-108/internal/audit"
	"hwj-gowork-108/internal/clock"
	"hwj-gowork-108/internal/repo"
)

// HandlerDeps 作业处理器公共依赖。
type HandlerDeps struct {
	Clock clock.Clock
	Audit audit.Recorder
}

// HandleSamplingTimeout 采样超时作业：窗口结束仍未采样的计划标记过期。
func HandleSamplingTimeout(d HandlerDeps) Handler {
	return func(ctx context.Context, r *repo.Repos, payload string) error {
		var p struct {
			PlanID string `json:"plan_id"`
		}
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			return err
		}
		plan, err := r.SamplingPlans.Get(ctx, p.PlanID)
		if err != nil {
			return err
		}
		if plan.Status != "scheduled" {
			return nil // 已采样/已取消/已过期，幂等结束
		}
		if plan.WindowEnd >= d.Clock.Now().UnixMilli() {
			return nil // 窗口未结束（提前触发），不处理
		}
		expired, err := r.SamplingPlans.MarkExpired(ctx, plan.ID)
		if err != nil {
			return err
		}
		if expired {
			return d.Audit.Record(ctx, r, "sampling_plan", plan.ID, "plan_expired", "job", plan)
		}
		return nil
	}
}

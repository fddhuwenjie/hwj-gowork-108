package jobs

import (
	"context"
	"encoding/json"

	"hwj-gowork-108/internal/apperr"
	"hwj-gowork-108/internal/repo"
)

// HandleTransferImminent 转场临期作业：已批准临近计划时间仍未取得许可的
// 转场申请落审计事件（报表查询 transfers-without-permit 提供实时视图）。
func HandleTransferImminent(d HandlerDeps) Handler {
	return func(ctx context.Context, r *repo.Repos, payload string) error {
		var p struct {
			TransferID string `json:"transfer_id"`
		}
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			return err
		}
		t, err := r.Transfers.Get(ctx, p.TransferID)
		if err != nil {
			return err
		}
		if t.Status != "approved" {
			return nil // 已完成/驳回/在途，无需提醒
		}
		if _, err := r.Permits.ByTransfer(ctx, t.ID); err == nil {
			return nil // 已取得许可
		} else {
			if ae, ok := err.(*apperr.Error); !ok || ae.Code != "not_found" {
				return err
			}
		}
		return d.Audit.Record(ctx, r, "transfer", t.ID, "transfer_imminent_no_permit", "job", map[string]any{
			"batch_id": t.BatchID, "scheduled_at": t.ScheduledAt,
		})
	}
}

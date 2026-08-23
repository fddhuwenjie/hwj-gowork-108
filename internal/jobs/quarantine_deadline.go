package jobs

import (
	"context"
	"encoding/json"

	"hwj-gowork-108/internal/repo"
)

// HandleQuarantineDeadline 隔离期限作业：超期未解除的隔离记录标记 overdue。
func HandleQuarantineDeadline(d HandlerDeps) Handler {
	return func(ctx context.Context, r *repo.Repos, payload string) error {
		var p struct {
			RecordID string `json:"record_id"`
		}
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			return err
		}
		rec, err := r.Quarantines.Get(ctx, p.RecordID)
		if err != nil {
			return err
		}
		if rec.Status != "active" {
			return nil // 已解除，幂等结束
		}
		if rec.Deadline >= d.Clock.Now().UnixMilli() {
			return nil // 未到期限
		}
		overdue, err := r.Quarantines.MarkOverdue(ctx, rec.ID)
		if err != nil {
			return err
		}
		if overdue {
			return d.Audit.Record(ctx, r, "quarantine", rec.ID, "quarantine_overdue", "job", rec)
		}
		return nil
	}
}

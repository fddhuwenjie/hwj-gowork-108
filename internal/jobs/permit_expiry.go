package jobs

import (
	"context"
	"encoding/json"

	"hwj-gowork-108/internal/repo"
)

// HandlePermitExpiry 许可到期作业：过期未使用的许可标记 expired。
func HandlePermitExpiry(d HandlerDeps) Handler {
	return func(ctx context.Context, r *repo.Repos, payload string) error {
		var p struct {
			PermitID string `json:"permit_id"`
		}
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			return err
		}
		permit, err := r.Permits.Get(ctx, p.PermitID)
		if err != nil {
			return err
		}
		if permit.Status != "issued" {
			return nil // 已使用/已吊销，幂等结束
		}
		if permit.ExpiresAt >= d.Clock.Now().UnixMilli() {
			return nil // 未到期
		}
		expired, err := r.Permits.MarkExpired(ctx, permit.ID)
		if err != nil {
			return err
		}
		if expired {
			return d.Audit.Record(ctx, r, "permit", permit.ID, "permit_expired", "job", permit)
		}
		return nil
	}
}

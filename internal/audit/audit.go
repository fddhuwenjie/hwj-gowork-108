// Package audit 提供不可变审计事件的记录辅助，所有写路径共用。
package audit

import (
	"context"
	"encoding/json"

	"hwj-gowork-108/internal/clock"
	"hwj-gowork-108/internal/domain"
	"hwj-gowork-108/internal/repo"
)

// Recorder 审计记录器。
type Recorder struct {
	Clock clock.Clock
}

// NewRecorder 创建审计记录器。
func NewRecorder(c clock.Clock) Recorder { return Recorder{Clock: c} }

// Record 在当前事务内追加审计事件；payload 序列化为 JSON。
func (r Recorder) Record(ctx context.Context, repos *repo.Repos, entityType, entityID, action, actor string, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return repos.Audit.Insert(ctx, &domain.AuditEvent{
		ID:         domain.NewID(),
		EntityType: entityType,
		EntityID:   entityID,
		Action:     action,
		Actor:      actor,
		Payload:    string(body),
		CreatedAt:  r.Clock.Now().UnixMilli(),
	})
}

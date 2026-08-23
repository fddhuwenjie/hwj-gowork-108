package service

import (
	"context"

	"hwj-gowork-108/internal/domain"
	"hwj-gowork-108/internal/repo"
)

// AuditService 审计事件查询服务。
type AuditService struct{ Base }

// List 分页查询审计事件（可按实体过滤）。
func (s *AuditService) List(ctx context.Context, entityType, entityID string, p domain.Page) (domain.Paged[domain.AuditEvent], error) {
	var out domain.Paged[domain.AuditEvent]
	err := s.UoW.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		items, err := r.Audit.List(ctx, entityType, entityID, p)
		if err != nil {
			return err
		}
		out = domain.NewPaged(items, p.Limit, func(e domain.AuditEvent) string { return e.ID })
		return nil
	})
	return out, err
}

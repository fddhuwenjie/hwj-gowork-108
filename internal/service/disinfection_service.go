package service

import (
	"context"
	"strings"

	"hwj-gowork-108/internal/apperr"
	"hwj-gowork-108/internal/domain"
	"hwj-gowork-108/internal/repo"
)

// DisinfectionService 消毒批次服务。
type DisinfectionService struct{ Base }

// CreateDisinfectionInput 消毒创建入参（幂等）。
type CreateDisinfectionInput struct {
	TargetType     string `json:"target_type"`
	TargetID       string `json:"target_id"`
	BatchID        string `json:"batch_id"`
	Agent          string `json:"agent"`
	Dose           string `json:"dose"`
	Operator       string `json:"operator"`
	ExpiresAt      int64  `json:"expires_at"`
	IdempotencyKey string `json:"idempotency_key"`
}

// Create 创建消毒批次（幂等）；cage/zone 目标必须存在。
func (s *DisinfectionService) Create(ctx context.Context, in CreateDisinfectionInput) (*domain.DisinfectionBatch, bool, error) {
	if !domain.ValidDisinfectionTarget(in.TargetType) || in.TargetID == "" || strings.TrimSpace(in.Agent) == "" {
		return nil, false, apperr.BadRequest("消毒目标类型、目标与药剂必填")
	}
	if in.ExpiresAt <= 0 {
		return nil, false, apperr.BadRequest("有效期截止 expires_at 必填")
	}
	reqHash := hashRequest(in)
	var replayed domain.DisinfectionBatch
	if hit, err := s.idemCheck(ctx, "disinfection_create", in.IdempotencyKey, reqHash, &replayed); err != nil {
		return nil, false, err
	} else if hit {
		return &replayed, true, nil
	}
	var out *domain.DisinfectionBatch
	err := s.UoW.Within(ctx, func(ctx context.Context, r *repo.Repos) error {
		switch in.TargetType {
		case domain.DisinfectionTargetCage:
			if _, err := r.Cages.Get(ctx, in.TargetID); err != nil {
				return err
			}
		case domain.DisinfectionTargetZone:
			if _, err := r.QuarantineZones.Get(ctx, in.TargetID); err != nil {
				return err
			}
		}
		if in.BatchID != "" {
			if _, err := r.Batches.Get(ctx, in.BatchID); err != nil {
				return err
			}
		}
		d := &domain.DisinfectionBatch{
			ID: domain.NewID(), TargetType: in.TargetType, TargetID: in.TargetID, BatchID: in.BatchID,
			Agent: in.Agent, Dose: in.Dose, Operator: in.Operator,
			StartedAt: s.now(), ExpiresAt: in.ExpiresAt, Status: domain.DisinfectionActive, Version: 1,
		}
		if err := r.Disinfections.Create(ctx, d); err != nil {
			return err
		}
		if err := s.Audit.Record(ctx, r, "disinfection", d.ID, "disinfection_created", in.Operator, d); err != nil {
			return err
		}
		if err := idemSave(ctx, r, "disinfection_create", in.IdempotencyKey, reqHash, 201, d); err != nil {
			return err
		}
		out = d
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	return out, false, nil
}

// Close 关闭消毒批次（乐观锁）。
func (s *DisinfectionService) Close(ctx context.Context, id string, in VersionInput) (*domain.DisinfectionBatch, error) {
	err := s.UoW.Within(ctx, func(ctx context.Context, r *repo.Repos) error {
		if _, err := r.Disinfections.Get(ctx, id); err != nil {
			return err
		}
		if err := r.Disinfections.Close(ctx, id, in.Version, s.now()); err != nil {
			return err
		}
		return s.Audit.Record(ctx, r, "disinfection", id, "disinfection_closed", "", in)
	})
	if err != nil {
		return nil, err
	}
	var out *domain.DisinfectionBatch
	err = s.UoW.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		var err error
		out, err = r.Disinfections.Get(ctx, id)
		return err
	})
	return out, err
}

// List 分页查询消毒批次。
func (s *DisinfectionService) List(ctx context.Context, targetType, status string, p domain.Page) (domain.Paged[domain.DisinfectionBatch], error) {
	var out domain.Paged[domain.DisinfectionBatch]
	err := s.UoW.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		items, err := r.Disinfections.List(ctx, targetType, status, p)
		if err != nil {
			return err
		}
		out = domain.NewPaged(items, p.Limit, func(d domain.DisinfectionBatch) string { return d.ID })
		return nil
	})
	return out, err
}

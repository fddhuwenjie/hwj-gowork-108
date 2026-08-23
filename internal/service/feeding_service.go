package service

import (
	"context"
	"strings"

	"hwj-gowork-108/internal/apperr"
	"hwj-gowork-108/internal/domain"
	"hwj-gowork-108/internal/repo"
)

// FeedingService 投喂记录服务（只增历史）。
type FeedingService struct{ Base }

// RecordFeedingInput 投喂入参。
type RecordFeedingInput struct {
	BatchID  string  `json:"batch_id"`
	FeedType string  `json:"feed_type"`
	AmountKg float64 `json:"amount_kg"`
	Operator string  `json:"operator"`
}

// Record 记录投喂；要求批次当前确实在箱。
func (s *FeedingService) Record(ctx context.Context, cageID string, in RecordFeedingInput) (*domain.FeedingRecord, error) {
	if in.BatchID == "" || strings.TrimSpace(in.FeedType) == "" || in.AmountKg <= 0 {
		return nil, apperr.BadRequest("批次、饲料类型必填且投喂量必须为正")
	}
	now := s.now()
	rec := &domain.FeedingRecord{
		ID: domain.NewID(), CageID: cageID, BatchID: in.BatchID, FeedType: in.FeedType,
		AmountKg: in.AmountKg, FedAt: now, Operator: in.Operator, CreatedAt: now,
	}
	err := s.UoW.Within(ctx, func(ctx context.Context, r *repo.Repos) error {
		if _, err := r.Stocks.ActiveByCageAndBatch(ctx, cageID, in.BatchID); err != nil {
			if apperrIsNotFound(err) {
				return apperr.StateConflict("批次不在该网箱，禁止投喂")
			}
			return err
		}
		return r.Feedings.Insert(ctx, rec)
	})
	if err != nil {
		return nil, err
	}
	return rec, nil
}

// ListByCage 分页查询投喂历史。
func (s *FeedingService) ListByCage(ctx context.Context, cageID string, p domain.Page) (domain.Paged[domain.FeedingRecord], error) {
	var out domain.Paged[domain.FeedingRecord]
	err := s.UoW.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		items, err := r.Feedings.ListByCage(ctx, cageID, p)
		if err != nil {
			return err
		}
		out = domain.NewPaged(items, p.Limit, func(f domain.FeedingRecord) string { return f.ID })
		return nil
	})
	return out, err
}

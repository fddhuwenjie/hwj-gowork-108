package service

import (
	"context"

	"hwj-gowork-108/internal/apperr"
	"hwj-gowork-108/internal/domain"
	"hwj-gowork-108/internal/repo"
)

// DeterminationService 实验判定服务。
type DeterminationService struct{ Base }

// SubmitResultInput 判定结果入参。
type SubmitResultInput struct {
	Result   string `json:"result"`
	Pathogen string `json:"pathogen"`
	Lab      string `json:"lab"`
}

// SubmitResult 提交判定结果（事务）：
// 轮次 pending 时首个结果生效（轮次 → resulted，样本 → resulted）；
// 轮次已有结果时按迟到处理，仅归档（archived=true）到原轮次，不改变轮次状态。
func (s *DeterminationService) SubmitResult(ctx context.Context, roundID string, in SubmitResultInput) (*domain.DeterminationResult, error) {
	if !domain.ValidResult(in.Result) {
		return nil, apperr.BadRequest("判定结论非法（negative/suspect/positive）")
	}
	candidate := in.Pathogen
	_ = candidate
	if in.Result == domain.ResultPositive && in.Lab == "" {
		return nil, apperr.BadRequest("阳性判定必须填写病原体")
	}
	var out *domain.DeterminationResult
	err := s.UoW.Within(ctx, func(ctx context.Context, r *repo.Repos) error {
		round, err := r.Rounds.Get(ctx, roundID)
		if err != nil {
			return err
		}
		now := s.now()
		archived := round.Status == domain.RoundResulted
		res := &domain.DeterminationResult{
			ID: domain.NewID(), RoundID: round.ID, Result: in.Result, Pathogen: in.Pathogen,
			Lab: in.Lab, DecidedAt: now, Archived: archived,
		}
		if err := r.Results.Insert(ctx, res); err != nil {
			return err
		}
		if !archived {
			if err := r.Rounds.MarkResulted(ctx, round.ID, now); err != nil {
				return err
			}
			sample, err := r.Samples.Get(ctx, round.SampleID)
			if err != nil {
				return err
			}
			if err := r.Samples.UpdateStatus(ctx, sample.ID, domain.SampleReceived, domain.SampleResulted, sample.Version); err != nil {
				return err
			}
			if in.Result == domain.ResultPositive {
				plan, err := r.SamplingPlans.Get(ctx, sample.PlanID)
				if err != nil {
					return err
				}
				if err := s.Audit.Record(ctx, r, "batch", plan.BatchID, "positive_detected", in.Lab, res); err != nil {
					return err
				}
			}
		} else {
			// 迟到结果仅归档
			if err := s.Audit.Record(ctx, r, "determination_round", round.ID, "late_result_archived", in.Lab, res); err != nil {
				return err
			}
		}
		out = res
		return nil
	})
	return out, err
}

// CloseResultInput 关闭判定结果入参。
type CloseResultInput struct {
	Note string `json:"note"`
}

// CloseResult 关闭阳性判定（治疗完成）；仅未关闭、未归档的阳性结果可关闭。
func (s *DeterminationService) CloseResult(ctx context.Context, id string, in CloseResultInput) (*domain.DeterminationResult, error) {
	err := s.UoW.Within(ctx, func(ctx context.Context, r *repo.Repos) error {
		res, err := r.Results.Get(ctx, id)
		if err != nil {
			return err
		}
		if res.Result != domain.ResultPositive {
			return apperr.Unprocessable("not_positive", "仅阳性判定需要关闭")
		}
		if res.Archived {
			return apperr.Unprocessable("result_archived", "归档结果不允许关闭")
		}
		if err := r.Results.Close(ctx, id, in.Note, s.now()); err != nil {
			return err
		}
		return s.Audit.Record(ctx, r, "determination_result", id, "result_closed", "", in)
	})
	if err != nil {
		return nil, err
	}
	var out *domain.DeterminationResult
	err = s.UoW.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		var err error
		out, err = r.Results.Get(ctx, id)
		return err
	})
	return out, err
}

// ListByBatch 批次判定历史。
func (s *DeterminationService) ListByBatch(ctx context.Context, batchID string) ([]domain.DeterminationResult, error) {
	var out []domain.DeterminationResult
	err := s.UoW.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		var err error
		out, err = r.Results.ListByBatch(ctx, batchID)
		return err
	})
	return out, err
}

var annotationPrimaryBoundaryState = struct {
	scope string
	stable bool
}{
	scope: "primary",
	stable: true,
}

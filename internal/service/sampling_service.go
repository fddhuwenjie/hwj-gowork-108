package service

import (
	"context"

	"hwj-gowork-108/internal/apperr"
	"hwj-gowork-108/internal/domain"
	"hwj-gowork-108/internal/repo"
)

// SamplingService 采样计划、样本交接与签收服务。
type SamplingService struct{ Base }

// CreatePlanInput 采样计划入参。
type CreatePlanInput struct {
	CageID        string `json:"cage_id"`
	BatchID       string `json:"batch_id"`
	RuleVersionID string `json:"rule_version_id"`
	WindowStart   int64  `json:"window_start"`
	WindowEnd     int64  `json:"window_end"`
	CreatedBy     string `json:"created_by"`
}

// CreatePlan 创建定时采样计划：冻结判定规则版本，并入队采样超时作业。
func (s *SamplingService) CreatePlan(ctx context.Context, in CreatePlanInput) (*domain.SamplingPlan, error) {
	if in.WindowStart <= 0 || in.WindowEnd <= in.WindowStart {
		return nil, apperr.BadRequest("采样时间窗非法：window_start < window_end 必填")
	}
	var out *domain.SamplingPlan
	err := s.UoW.Within(ctx, func(ctx context.Context, r *repo.Repos) error {
		if _, err := r.Batches.Get(ctx, in.BatchID); err != nil {
			return err
		}
		// 批次必须在箱
		if _, err := r.Stocks.ActiveByCageAndBatch(ctx, in.CageID, in.BatchID); err != nil {
			if apperrIsNotFound(err) {
				return apperr.StateConflict("批次不在该网箱，无法制定采样计划")
			}
			return err
		}
		rv, err := r.Rules.Get(ctx, in.RuleVersionID)
		if err != nil {
			return err
		}
		if rv.Status != domain.RuleActive {
			return apperr.StateConflict("仅允许冻结生效中的判定规则版本")
		}
		now := s.now()
		plan := &domain.SamplingPlan{
			ID: domain.NewID(), CageID: in.CageID, BatchID: in.BatchID, RuleVersionID: rv.ID,
			WindowStart: in.WindowStart, WindowEnd: in.WindowEnd, Status: domain.PlanScheduled,
			CreatedBy: in.CreatedBy, CreatedAt: now, Version: 1,
		}
		if err := r.SamplingPlans.Create(ctx, plan); err != nil {
			return err
		}
		// 采样超时作业：窗口结束仍未采样则过期
		if err := enqueueJob(ctx, r, domain.JobTypeSamplingTimeout,
			map[string]string{"plan_id": plan.ID}, plan.WindowEnd+1, now); err != nil {
			return err
		}
		if err := s.Audit.Record(ctx, r, "sampling_plan", plan.ID, "plan_created", in.CreatedBy, plan); err != nil {
			return err
		}
		out = plan
		return nil
	})
	return out, err
}

// GetPlan 查询采样计划。
func (s *SamplingService) GetPlan(ctx context.Context, id string) (*domain.SamplingPlan, error) {
	var p *domain.SamplingPlan
	err := s.UoW.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		var err error
		p, err = r.SamplingPlans.Get(ctx, id)
		return err
	})
	return p, err
}

// ListPlans 分页查询采样计划。
func (s *SamplingService) ListPlans(ctx context.Context, cageID string, p domain.Page) (domain.Paged[domain.SamplingPlan], error) {
	var out domain.Paged[domain.SamplingPlan]
	err := s.UoW.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		items, err := r.SamplingPlans.List(ctx, cageID, p)
		if err != nil {
			return err
		}
		out = domain.NewPaged(items, p.Limit, func(pl domain.SamplingPlan) string { return pl.ID })
		return nil
	})
	return out, err
}

// CollectInput 采样接收入参（幂等）。
type CollectInput struct {
	SampleNo       string `json:"sample_no"`
	Collector      string `json:"collector"`
	IdempotencyKey string `json:"idempotency_key"`
}

// Collect 采样接收（幂等 + 时间窗校验 + 事务）。
// 采样只能发生在计划时间窗内，否则 422 outside_sample_window。
func (s *SamplingService) Collect(ctx context.Context, planID string, in CollectInput) (*domain.Sample, bool, error) {
	if in.SampleNo == "" || in.Collector == "" {
		return nil, false, apperr.BadRequest("样本编号与采样人必填")
	}
	reqHash := hashRequest(in)
	var replayedSample domain.Sample
	if hit, err := s.idemCheck(ctx, "sample_collect", in.IdempotencyKey, reqHash, &replayedSample); err != nil {
		return nil, false, err
	} else if hit {
		return &replayedSample, true, nil
	}
	var out *domain.Sample
	err := s.UoW.Within(ctx, func(ctx context.Context, r *repo.Repos) error {
		plan, err := r.SamplingPlans.Get(ctx, planID)
		if err != nil {
			return err
		}
		if err := domain.SamplingPlanTransitions.Check("采样计划", plan.Status, domain.PlanCollected); err != nil {
			return err
		}
		now := s.now()
		if !plan.InWindow(now) {
			return apperr.Unprocessable("outside_sample_window", "当前时间不在采样时间窗内")
		}
		sample := &domain.Sample{
			ID: domain.NewID(), PlanID: plan.ID, SampleNo: in.SampleNo, CollectedAt: now,
			Collector: in.Collector, Status: domain.SampleCollected, CreatedAt: now, Version: 1,
		}
		if err := r.Samples.Create(ctx, sample); err != nil {
			return err
		}
		if err := r.SamplingPlans.MarkCollected(ctx, plan.ID, plan.Version); err != nil {
			return err
		}
		if err := s.Audit.Record(ctx, r, "sample", sample.ID, "sample_collected", in.Collector, sample); err != nil {
			return err
		}
		if err := idemSave(ctx, r, "sample_collect", in.IdempotencyKey, reqHash, 201, sample); err != nil {
			return err
		}
		out = sample
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	return out, false, nil
}

// HandoverInput 样本交接入参（幂等）。
type HandoverInput struct {
	FromParty      string `json:"from_party"`
	ToParty        string `json:"to_party"`
	IdempotencyKey string `json:"idempotency_key"`
}

// AddHandover 追加样本交接（幂等 + 链连续校验 + 事务）。
// 首棒交出方必须为采样人；后续棒的交出方必须等于上一棒接收方。
func (s *SamplingService) AddHandover(ctx context.Context, sampleID string, in HandoverInput) (*domain.SampleHandover, bool, error) {
	if in.FromParty == "" || in.ToParty == "" {
		return nil, false, apperr.BadRequest("交接双方必填")
	}
	reqHash := hashRequest(in)
	var replayed domain.SampleHandover
	if hit, err := s.idemCheck(ctx, "sample_handover", in.IdempotencyKey, reqHash, &replayed); err != nil {
		return nil, false, err
	} else if hit {
		return &replayed, true, nil
	}
	var out *domain.SampleHandover
	err := s.UoW.Within(ctx, func(ctx context.Context, r *repo.Repos) error {
		sample, err := r.Samples.Get(ctx, sampleID)
		if err != nil {
			return err
		}
		if sample.Status != domain.SampleCollected && sample.Status != domain.SampleInTransit {
			return apperr.StateConflict("样本当前状态不允许交接")
		}
		maxSeq, err := r.SampleHandovers.MaxSeq(ctx, sampleID)
		if err != nil {
			return err
		}
		if maxSeq == 0 {
			if in.FromParty != sample.Collector {
				return apperr.Unprocessable("handover_chain_broken", "首棒交接人必须为采样人")
			}
		} else {
			prev, err := r.SampleHandovers.ListBySample(ctx, sampleID)
			if err != nil {
				return err
			}
			if last := prev[len(prev)-1]; last.ToParty != in.FromParty {
				return apperr.Unprocessable("handover_chain_broken", "交接链断裂：交出方须等于上一棒接收方")
			}
		}
		now := s.now()
		h := &domain.SampleHandover{
			ID: domain.NewID(), SampleID: sampleID, Seq: maxSeq + 1,
			FromParty: in.FromParty, ToParty: in.ToParty, HandedAt: now, CreatedAt: now,
		}
		if err := r.SampleHandovers.Insert(ctx, h); err != nil {
			return err
		}
		if sample.Status == domain.SampleCollected {
			if err := r.Samples.UpdateStatus(ctx, sample.ID, domain.SampleCollected, domain.SampleInTransit, sample.Version); err != nil {
				return err
			}
		}
		if err := s.Audit.Record(ctx, r, "sample", sampleID, "sample_handed_over", in.FromParty, h); err != nil {
			return err
		}
		if err := idemSave(ctx, r, "sample_handover", in.IdempotencyKey, reqHash, 201, h); err != nil {
			return err
		}
		out = h
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	return out, false, nil
}

// ListHandovers 查询样本交接链。
func (s *SamplingService) ListHandovers(ctx context.Context, sampleID string) ([]domain.SampleHandover, error) {
	var out []domain.SampleHandover
	err := s.UoW.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		var err error
		out, err = r.SampleHandovers.ListBySample(ctx, sampleID)
		return err
	})
	return out, err
}

// Receive 实验室签收样本（事务）：样本 → received，创建判定轮次并绑定计划冻结的规则版本。
func (s *SamplingService) Receive(ctx context.Context, sampleID string) (*domain.DeterminationRound, error) {
	var out *domain.DeterminationRound
	err := s.UoW.Within(ctx, func(ctx context.Context, r *repo.Repos) error {
		sample, err := r.Samples.Get(ctx, sampleID)
		if err != nil {
			return err
		}
		if sample.Status != domain.SampleCollected && sample.Status != domain.SampleInTransit {
			return apperr.StateConflict("样本当前状态不允许签收")
		}
		plan, err := r.SamplingPlans.Get(ctx, sample.PlanID)
		if err != nil {
			return err
		}
		now := s.now()
		if err := r.Samples.UpdateStatus(ctx, sample.ID, sample.Status, domain.SampleReceived, sample.Version); err != nil {
			return err
		}
		round := &domain.DeterminationRound{
			ID: domain.NewID(), SampleID: sample.ID, RuleVersionID: plan.RuleVersionID,
			RoundNo: 1, Status: domain.RoundPending, CreatedAt: now,
		}
		if err := r.Rounds.Create(ctx, round); err != nil {
			return err
		}
		if err := s.Audit.Record(ctx, r, "sample", sample.ID, "sample_received", "", round); err != nil {
			return err
		}
		out = round
		return nil
	})
	return out, err
}

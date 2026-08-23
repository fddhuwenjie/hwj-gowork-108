package service

import (
	"context"

	"hwj-gowork-108/internal/apperr"
	"hwj-gowork-108/internal/domain"
	"hwj-gowork-108/internal/repo"
)

// TransferService 转场申请服务。创建时冻结批次版本、源网箱库存快照、
// 判定规则版本与目的海域风险等级；交接时库存守恒扣减。
type TransferService struct {
	Base
	// ImminentLeadHours 转场临期提前量（小时），用于临期提醒作业的调度时刻。
	ImminentLeadHours int
}

// CreateTransferInput 转场申请入参。
type CreateTransferInput struct {
	BatchID       string `json:"batch_id"`
	SourceCageID  string `json:"source_cage_id"`
	DestSeaAreaID string `json:"dest_sea_area_id"`
	Quantity      int    `json:"quantity"`
	ScheduledAt   int64  `json:"scheduled_at"`
	Deadline      int64  `json:"deadline"`
	Reason        string `json:"reason"`
}

// Create 创建转场申请（事务 + 版本冻结）：
//  1. 批次须在源网箱在养且数量充足；
//  2. 冻结批次乐观锁版本、源网箱库存快照、采样计划冻结的规则版本、目的海域风险等级；
//  3. 批次 → transfer_pending，网箱 → transferring；
//  4. 入队转场临期作业。
func (s *TransferService) Create(ctx context.Context, in CreateTransferInput) (*domain.TransferRequest, error) {
	if in.Quantity <= 0 || in.BatchID == "" || in.SourceCageID == "" || in.DestSeaAreaID == "" {
		return nil, apperr.BadRequest("批次、源网箱、目的海域必填且数量必须为正")
	}
	if in.ScheduledAt <= 0 || in.Deadline < in.ScheduledAt {
		return nil, apperr.BadRequest("计划时间与最后期限非法")
	}
	var out *domain.TransferRequest
	err := s.UoW.Within(ctx, func(ctx context.Context, r *repo.Repos) error {
		b, err := r.Batches.Get(ctx, in.BatchID)
		if err != nil {
			return err
		}
		if err := domain.BatchTransitions.Check("鱼群批次", b.Status, domain.BatchTransferPending); err != nil {
			return err
		}
		if _, err := r.Transfers.ActiveByBatch(ctx, in.BatchID); err == nil {
			return apperr.StateConflict("批次存在进行中的转场申请")
		} else if !apperrIsNotFound(err) {
			return err
		}
		stock, err := r.Stocks.ActiveByCageAndBatch(ctx, in.SourceCageID, in.BatchID)
		if err != nil {
			if apperrIsNotFound(err) {
				return apperr.InventoryViolation("批次不在源网箱中")
			}
			return err
		}
		if in.Quantity > stock.Quantity {
			return apperr.InventoryViolation("转场数量超过源网箱在箱余量")
		}
		cage, err := r.Cages.Get(ctx, in.SourceCageID)
		if err != nil {
			return err
		}
		if err := domain.CageTransitions.Check("网箱", cage.Status, domain.CageTransferring); err != nil {
			return err
		}
		// 冻结水质规则版本：取批次在源网箱最近一张采样计划冻结的版本
		frozenRule, err := latestPlanRuleVersion(ctx, r, in.SourceCageID, in.BatchID)
		if err != nil {
			return err
		}
		dest, err := r.SeaAreas.Get(ctx, in.DestSeaAreaID)
		if err != nil {
			return err
		}
		if dest.Status != domain.SeaAreaActive {
			return apperr.StateConflict("目的海域不可用")
		}
		now := s.now()
		t := &domain.TransferRequest{
			ID: domain.NewID(), BatchID: in.BatchID, SourceCageID: in.SourceCageID,
			DestSeaAreaID: in.DestSeaAreaID, Quantity: in.Quantity, Status: domain.TransferPending,
			FrozenBatchVersion: b.Version, FrozenSourceQuantity: cage.CurrentQuantity,
			FrozenRuleVersionID: frozenRule, FrozenDestRiskLevel: dest.RiskLevel,
			ScheduledAt: in.ScheduledAt, Deadline: in.Deadline, Reason: in.Reason,
			CreatedAt: now, Version: 1,
		}
		if err := r.Transfers.Create(ctx, t); err != nil {
			return err
		}
		cage.Status = domain.CageTransferring
		if err := r.Cages.Update(ctx, cage); err != nil {
			return err
		}
		if err := r.Batches.UpdateStatus(ctx, b.ID, b.Status, domain.BatchTransferPending, b.Version, now); err != nil {
			return err
		}
		// 转场临期作业：计划时间前 lead 小时触发；已过则立即到期
		leadMs := int64(s.ImminentLeadHours) * 3600_000
		runAt := in.ScheduledAt - leadMs
		if runAt <= now {
			runAt = now
		}
		if err := enqueueJob(ctx, r, domain.JobTypeTransferImminent,
			map[string]string{"transfer_id": t.ID}, runAt, now); err != nil {
			return err
		}
		if err := s.Audit.Record(ctx, r, "transfer", t.ID, "transfer_created", "", t); err != nil {
			return err
		}
		out = t
		return nil
	})
	return out, err
}

// latestPlanRuleVersion 查找批次在网箱中最近采样计划冻结的规则版本。
func latestPlanRuleVersion(ctx context.Context, r *repo.Repos, cageID, batchID string) (string, error) {
	plans, err := r.SamplingPlans.List(ctx, cageID, domain.Page{Limit: 100})
	if err != nil {
		return "", err
	}
	frozen := ""
	for _, p := range plans {
		if p.BatchID == batchID {
			frozen = p.RuleVersionID
		}
	}
	if frozen == "" {
		return "", apperr.Unprocessable("no_sampling_plan", "批次缺少采样计划，无法冻结水质规则版本")
	}
	return frozen, nil
}

// Approve 审批通过：pending → approved。
func (s *TransferService) Approve(ctx context.Context, id string, in VersionInput) (*domain.TransferRequest, error) {
	return s.transition(ctx, id, in, domain.TransferPending, domain.TransferApproved, "transfer_approved", nil)
}

// Reject 审批驳回：pending → rejected，批次与网箱回退。
func (s *TransferService) Reject(ctx context.Context, id string, in VersionInput) (*domain.TransferRequest, error) {
	return s.transition(ctx, id, in, domain.TransferPending, domain.TransferRejected, "transfer_rejected",
		func(ctx context.Context, r *repo.Repos, t *domain.TransferRequest) error {
			return s.rollbackBatchAndCage(ctx, r, t)
		})
}

// Cancel 取消申请：pending/approved → cancelled，批次与网箱回退。
func (s *TransferService) Cancel(ctx context.Context, id string, in VersionInput) (*domain.TransferRequest, error) {
	var out *domain.TransferRequest
	err := s.UoW.Within(ctx, func(ctx context.Context, r *repo.Repos) error {
		t, err := r.Transfers.Get(ctx, id)
		if err != nil {
			return err
		}
		if err := domain.TransferTransitions.Check("转场申请", t.Status, domain.TransferCancelled); err != nil {
			return err
		}
		if t.Version != in.Version {
			return apperr.VersionConflict("转场申请")
		}
		if err := r.Transfers.UpdateStatus(ctx, id, t.Status, domain.TransferCancelled, in.Version, s.now()); err != nil {
			return err
		}
		if err := s.rollbackBatchAndCage(ctx, r, t); err != nil {
			return err
		}
		if err := s.Audit.Record(ctx, r, "transfer", id, "transfer_cancelled", "", t); err != nil {
			return err
		}
		out, err = r.Transfers.Get(ctx, id)
		return err
	})
	return out, err
}

// rollbackBatchAndCage 驳回/取消后回退批次与网箱状态。
func (s *TransferService) rollbackBatchAndCage(ctx context.Context, r *repo.Repos, t *domain.TransferRequest) error {
	now := s.now()
	b, err := r.Batches.Get(ctx, t.BatchID)
	if err != nil {
		return err
	}
	if b.Status == domain.BatchTransferPending {
		if err := r.Batches.UpdateStatus(ctx, b.ID, domain.BatchTransferPending, domain.BatchStocked, b.Version, now); err != nil {
			return err
		}
	}
	cage, err := r.Cages.Get(ctx, t.SourceCageID)
	if err != nil {
		return err
	}
	if cage.Status == domain.CageTransferring {
		cage.Status = domain.CageStocked
		if err := r.Cages.Update(ctx, cage); err != nil {
			return err
		}
	}
	return nil
}

// transition 通用状态迁移辅助。
func (s *TransferService) transition(ctx context.Context, id string, in VersionInput, from, to, action string,
	after func(ctx context.Context, r *repo.Repos, t *domain.TransferRequest) error) (*domain.TransferRequest, error) {
	var out *domain.TransferRequest
	err := s.UoW.Within(ctx, func(ctx context.Context, r *repo.Repos) error {
		t, err := r.Transfers.Get(ctx, id)
		if err != nil {
			return err
		}
		if err := domain.TransferTransitions.Check("转场申请", t.Status, to); err != nil {
			return err
		}
		if t.Version != in.Version {
			return apperr.VersionConflict("转场申请")
		}
		if err := r.Transfers.UpdateStatus(ctx, id, from, to, in.Version, s.now()); err != nil {
			return err
		}
		if after != nil {
			if err := after(ctx, r, t); err != nil {
				return err
			}
		}
		if err := s.Audit.Record(ctx, r, "transfer", id, action, "", t); err != nil {
			return err
		}
		out, err = r.Transfers.Get(ctx, id)
		return err
	})
	return out, err
}

// TransferHandoverInput 转场交接入参。
type TransferHandoverInput struct {
	FromParty string `json:"from_party"`
	ToParty   string `json:"to_party"`
	Quantity  int    `json:"quantity"`
}

// AddHandover 转场运输交接（事务 + 库存守恒扣减）：
// 交接链连续（seq>1 时交出方须等于上一棒接收方）；
// 累计数量不得超过申请量与冻结库存快照；
// 每棒在事务内扣减源网箱库存与账本；最后一棒将申请与批次推进到 in_transit。
func (s *TransferService) AddHandover(ctx context.Context, transferID string, in TransferHandoverInput) (*domain.TransferHandover, error) {
	if in.Quantity <= 0 || in.FromParty == "" || in.ToParty == "" {
		return nil, apperr.BadRequest("交接双方与数量必填")
	}
	var out *domain.TransferHandover
	err := s.UoW.Within(ctx, func(ctx context.Context, r *repo.Repos) error {
		t, err := r.Transfers.Get(ctx, transferID)
		if err != nil {
			return err
		}
		if t.Status != domain.TransferApproved && t.Status != domain.TransferInTransit {
			return apperr.StateConflict("转场申请未批准，禁止交接")
		}
		// 链连续性
		maxSeq, err := r.TransferHandover.MaxSeq(ctx, transferID)
		if err != nil {
			return err
		}
		if maxSeq > 0 {
			prev, err := r.TransferHandover.ListByTransfer(ctx, transferID)
			if err != nil {
				return err
			}
			if last := prev[len(prev)-1]; last.ToParty != in.FromParty {
				return apperr.Unprocessable("handover_chain_broken", "交接链断裂：交出方须等于上一棒接收方")
			}
		}
		// 守恒：累计交接量不得超过申请量与冻结快照
		sum, err := r.TransferHandover.SumQuantity(ctx, transferID)
		if err != nil {
			return err
		}
		if sum+in.Quantity > t.Quantity || sum+in.Quantity > t.FrozenSourceQuantity {
			return apperr.InventoryViolation("累计交接数量超过申请量或冻结库存快照")
		}
		now := s.now()
		// 事务内扣减账本与网箱库存
		if err := r.Stocks.ReduceActive(ctx, t.SourceCageID, t.BatchID, in.Quantity, now); err != nil {
			return apperr.InventoryViolation("源网箱余量不足，扣减失败")
		}
		cage, err := r.Cages.Get(ctx, t.SourceCageID)
		if err != nil {
			return err
		}
		cage.CurrentQuantity -= in.Quantity
		if cage.CurrentQuantity < 0 {
			return apperr.InventoryViolation("网箱库存将为负，拒绝交接")
		}
		if err := r.Cages.Update(ctx, cage); err != nil {
			return err
		}
		h := &domain.TransferHandover{
			ID: domain.NewID(), TransferID: transferID, Seq: maxSeq + 1,
			FromParty: in.FromParty, ToParty: in.ToParty, Quantity: in.Quantity,
			HandedAt: now, CreatedAt: now,
		}
		if err := r.TransferHandover.Insert(ctx, h); err != nil {
			return err
		}
		// 最后一棒：申请 → in_transit，批次 → in_transit
		if sum+in.Quantity == t.Quantity {
			if err := r.Transfers.UpdateStatus(ctx, t.ID, domain.TransferApproved, domain.TransferInTransit, t.Version, now); err != nil {
				return err
			}
			b, err := r.Batches.Get(ctx, t.BatchID)
			if err != nil {
				return err
			}
			if err := r.Batches.UpdateStatus(ctx, b.ID, domain.BatchTransferPending, domain.BatchInTransit, b.Version, now); err != nil {
				return err
			}
		}
		if err := s.Audit.Record(ctx, r, "transfer", transferID, "transfer_handed_over", in.FromParty, h); err != nil {
			return err
		}
		out = h
		return nil
	})
	return out, err
}

// Get 查询转场申请。
func (s *TransferService) Get(ctx context.Context, id string) (*domain.TransferRequest, error) {
	var t *domain.TransferRequest
	err := s.UoW.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		var err error
		t, err = r.Transfers.Get(ctx, id)
		return err
	})
	return t, err
}

// ListHandovers 查询转场交接链。
func (s *TransferService) ListHandovers(ctx context.Context, transferID string) ([]domain.TransferHandover, error) {
	var out []domain.TransferHandover
	err := s.UoW.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		var err error
		out, err = r.TransferHandover.ListByTransfer(ctx, transferID)
		return err
	})
	return out, err
}

// List 分页查询转场申请。
func (s *TransferService) List(ctx context.Context, batchID, status string, p domain.Page) (domain.Paged[domain.TransferRequest], error) {
	var out domain.Paged[domain.TransferRequest]
	err := s.UoW.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		items, err := r.Transfers.List(ctx, batchID, status, p)
		if err != nil {
			return err
		}
		out = domain.NewPaged(items, p.Limit, func(t domain.TransferRequest) string { return t.ID })
		return nil
	})
	return out, err
}

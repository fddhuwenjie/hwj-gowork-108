package service

import (
	"context"
	"fmt"

	"hwj-gowork-108/internal/apperr"
	"hwj-gowork-108/internal/domain"
	"hwj-gowork-108/internal/repo"
)

// PermitService 放养许可服务。签发执行合规闸口：
// 存在未关闭阳性判定或未关闭消毒记录时禁止签发。
type PermitService struct{ Base }

// IssuePermitInput 许可签发入参（幂等）。
type IssuePermitInput struct {
	DestCageID     string `json:"dest_cage_id"`
	ExpiresAt      int64  `json:"expires_at"`
	IdempotencyKey string `json:"idempotency_key"`
}

// Issue 签发放养许可（幂等 + 事务）：
//  1. 转场申请须为 approved 或 in_transit；
//  2. 目的网箱须属于申请冻结的目的海域且为空箱（deployed/cleared）；
//  3. 合规闸口：批次无未关闭阳性判定、无未关闭消毒记录，源网箱无未关闭消毒；
//  4. 入队许可到期作业。
func (s *PermitService) Issue(ctx context.Context, transferID string, in IssuePermitInput) (*domain.StockingPermit, bool, error) {
	if in.DestCageID == "" || in.ExpiresAt <= 0 {
		return nil, false, apperr.BadRequest("目的网箱与许可到期时间必填")
	}
	reqHash := hashRequest(in)
	var replayed domain.StockingPermit
	if hit, err := s.idemCheck(ctx, "permit_issue", in.IdempotencyKey, reqHash, &replayed); err != nil {
		return nil, false, err
	} else if hit {
		return &replayed, true, nil
	}
	var out *domain.StockingPermit
	err := s.UoW.Within(ctx, func(ctx context.Context, r *repo.Repos) error {
		t, err := r.Transfers.Get(ctx, transferID)
		if err != nil {
			return err
		}
		if t.Status != domain.TransferApproved && t.Status != domain.TransferInTransit {
			return apperr.StateConflict("转场申请未批准，禁止签发许可")
		}
		if _, err := r.Permits.ByTransfer(ctx, transferID); err == nil {
			return apperr.StateConflict("该转场申请已签发许可")
		} else if !apperrIsNotFound(err) {
			return err
		}
		dest, err := r.Cages.Get(ctx, in.DestCageID)
		if err != nil {
			return err
		}
		if dest.SeaAreaID != t.DestSeaAreaID {
			return apperr.Unprocessable("permit_gate_blocked", "目的网箱不属于转场申请的目的海域")
		}
		if dest.Status != domain.CageDeployed && dest.Status != domain.CageCleared {
			return apperr.StateConflict("目的网箱须为空箱（deployed/cleared）")
		}
		if !dest.HasCapacity(t.Quantity) {
			return apperr.InventoryViolation("目的网箱容量不足")
		}
		// 合规闸口
		open, err := r.Results.OpenPositiveByBatch(ctx, t.BatchID)
		if err != nil {
			return err
		}
		if len(open) > 0 {
			return apperr.Unprocessable("permit_gate_blocked", "批次存在未关闭的阳性判定，禁止签发许可")
		}
		openDis, err := r.Disinfections.OpenByBatch(ctx, t.BatchID)
		if err != nil {
			return err
		}
		if len(openDis) > 0 {
			return apperr.Unprocessable("permit_gate_blocked", "批次存在未关闭的消毒记录，禁止签发许可")
		}
		openCageDis, err := r.Disinfections.OpenByCage(ctx, t.SourceCageID)
		if err != nil {
			return err
		}
		if len(openCageDis) > 0 {
			return apperr.Unprocessable("permit_gate_blocked", "源网箱存在未关闭的消毒记录，禁止签发许可")
		}
		now := s.now()
		id := domain.NewID()
		p := &domain.StockingPermit{
			ID: id, PermitNo: fmt.Sprintf("PM-%s", id[:12]), TransferID: t.ID, BatchID: t.BatchID,
			DestCageID: in.DestCageID, Quantity: t.Quantity, Status: domain.PermitIssued,
			IssuedAt: now, ExpiresAt: in.ExpiresAt, Version: 1,
		}
		if err := r.Permits.Create(ctx, p); err != nil {
			return err
		}
		if err := enqueueJob(ctx, r, domain.JobTypePermitExpiry,
			map[string]string{"permit_id": p.ID}, p.ExpiresAt+1, now); err != nil {
			return err
		}
		if err := s.Audit.Record(ctx, r, "permit", p.ID, "permit_issued", "", p); err != nil {
			return err
		}
		if err := idemSave(ctx, r, "permit_issue", in.IdempotencyKey, reqHash, 201, p); err != nil {
			return err
		}
		out = p
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	return out, false, nil
}

// Use 使用许可入场（事务）：
// 目的网箱入库（账本+数量+状态）、许可 → used、批次 → restocked、
// 转场 → completed；源网箱清空时联动 transferring → cleared。
func (s *PermitService) Use(ctx context.Context, permitID string) (*domain.StockingPermit, error) {
	err := s.UoW.Within(ctx, func(ctx context.Context, r *repo.Repos) error {
		p, err := r.Permits.Get(ctx, permitID)
		if err != nil {
			return err
		}
		if err := domain.PermitTransitions.Check("放养许可", p.Status, domain.PermitUsed); err != nil {
			return err
		}
		now := s.now()
		if !p.Usable(now) {
			return apperr.Unprocessable("permit_expired", "许可已过期，禁止使用")
		}
		t, err := r.Transfers.Get(ctx, p.TransferID)
		if err != nil {
			return err
		}
		if t.Status != domain.TransferInTransit {
			return apperr.StateConflict("转场未完成运输交接，禁止使用许可")
		}
		dest, err := r.Cages.Get(ctx, p.DestCageID)
		if err != nil {
			return err
		}
		if !dest.HasCapacity(p.Quantity) {
			return apperr.InventoryViolation("目的网箱容量不足")
		}
		// 批次当前不得在箱（不变式兜底）
		if _, err := r.Stocks.ActiveByBatch(ctx, p.BatchID); err == nil {
			return apperr.InventoryViolation("批次仍在网箱中，禁止重复入场")
		} else if !apperrIsNotFound(err) {
			return err
		}
		// 目的网箱入库
		if err := r.Stocks.Insert(ctx, &domain.CageStock{
			ID: domain.NewID(), CageID: dest.ID, BatchID: p.BatchID, Quantity: p.Quantity, StockedAt: now,
		}); err != nil {
			return err
		}
		dest.CurrentQuantity += p.Quantity
		if err := domain.CageTransitions.Check("网箱", dest.Status, domain.CageStocked); err != nil {
			return err
		}
		dest.Status = domain.CageStocked
		if err := r.Cages.Update(ctx, dest); err != nil {
			return err
		}
		// 许可 → used
		if err := r.Permits.UpdateStatus(ctx, p.ID, domain.PermitIssued, domain.PermitUsed, p.Version, now); err != nil {
			return err
		}
		// 批次 → restocked，转场 → completed
		b, err := r.Batches.Get(ctx, p.BatchID)
		if err != nil {
			return err
		}
		if err := r.Batches.UpdateStatus(ctx, b.ID, domain.BatchInTransit, domain.BatchRestocked, b.Version, now); err != nil {
			return err
		}
		if err := r.Transfers.UpdateStatus(ctx, t.ID, domain.TransferInTransit, domain.TransferCompleted, t.Version, now); err != nil {
			return err
		}
		// 源网箱联动清空确认
		src, err := r.Cages.Get(ctx, t.SourceCageID)
		if err != nil {
			return err
		}
		if src.Status == domain.CageTransferring && src.CurrentQuantity == 0 {
			src.Status = domain.CageCleared
			src.ClearedAt = &now
			if err := r.Cages.Update(ctx, src); err != nil {
				return err
			}
		}
		return s.Audit.Record(ctx, r, "permit", p.ID, "permit_used", "", map[string]any{
			"permit_id": p.ID, "dest_cage_id": dest.ID, "quantity": p.Quantity,
		})
	})
	if err != nil {
		return nil, err
	}
	var out *domain.StockingPermit
	err = s.UoW.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		var err error
		out, err = r.Permits.Get(ctx, permitID)
		return err
	})
	return out, err
}

// List 分页查询许可。
func (s *PermitService) List(ctx context.Context, batchID string, p domain.Page) (domain.Paged[domain.StockingPermit], error) {
	var out domain.Paged[domain.StockingPermit]
	err := s.UoW.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		items, err := r.Permits.List(ctx, batchID, p)
		if err != nil {
			return err
		}
		out = domain.NewPaged(items, p.Limit, func(pm domain.StockingPermit) string { return pm.ID })
		return nil
	})
	return out, err
}

// Get 查询许可。
func (s *PermitService) Get(ctx context.Context, id string) (*domain.StockingPermit, error) {
	var p *domain.StockingPermit
	err := s.UoW.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		var err error
		p, err = r.Permits.Get(ctx, id)
		return err
	})
	return p, err
}

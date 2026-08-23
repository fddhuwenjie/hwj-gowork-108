package service

import (
	"context"
	"strings"

	"hwj-gowork-108/internal/apperr"
	"hwj-gowork-108/internal/domain"
	"hwj-gowork-108/internal/repo"
)

// QuarantineService 隔离区与隔离记录服务。
type QuarantineService struct{ Base }

// CreateZoneInput 隔离区建档入参。
type CreateZoneInput struct {
	SeaAreaID string `json:"sea_area_id"`
	Name      string `json:"name"`
	Capacity  int    `json:"capacity"`
}

// CreateZone 创建隔离区。
func (s *QuarantineService) CreateZone(ctx context.Context, in CreateZoneInput) (*domain.QuarantineZone, error) {
	if strings.TrimSpace(in.Name) == "" || in.Capacity < 0 {
		return nil, apperr.BadRequest("隔离区名称必填且容量不能为负")
	}
	z := &domain.QuarantineZone{
		ID: domain.NewID(), SeaAreaID: in.SeaAreaID, Name: in.Name, Capacity: in.Capacity,
		Status: domain.ZoneActive, CreatedAt: s.now(), Version: 1,
	}
	err := s.UoW.Within(ctx, func(ctx context.Context, r *repo.Repos) error {
		if _, err := r.SeaAreas.Get(ctx, in.SeaAreaID); err != nil {
			return err
		}
		return r.QuarantineZones.Create(ctx, z)
	})
	if err != nil {
		return nil, err
	}
	return z, nil
}

// QuarantineBatchInput 批次隔离入参。
type QuarantineBatchInput struct {
	ZoneID   string `json:"zone_id"`
	ResultID string `json:"result_id"`
	Reason   string `json:"reason"`
	Deadline int64  `json:"deadline"`
}

// QuarantineBatch 异常隔离（事务）：要求批次在养、阳性判定未关闭；
// 批次 → quarantined，并入队隔离期限作业。
func (s *QuarantineService) QuarantineBatch(ctx context.Context, batchID string, in QuarantineBatchInput) (*domain.QuarantineRecord, error) {
	if in.ZoneID == "" || in.ResultID == "" || in.Deadline <= 0 {
		return nil, apperr.BadRequest("隔离区、判定结果与期限必填")
	}
	var out *domain.QuarantineRecord
	err := s.UoW.Within(ctx, func(ctx context.Context, r *repo.Repos) error {
		b, err := r.Batches.Get(ctx, batchID)
		if err != nil {
			return err
		}
		if err := domain.BatchTransitions.Check("鱼群批次", b.Status, domain.BatchQuarantined); err != nil {
			return err
		}
		zone, err := r.QuarantineZones.Get(ctx, in.ZoneID)
		if err != nil {
			return err
		}
		if zone.Status != domain.ZoneActive {
			return apperr.StateConflict("隔离区不可用")
		}
		res, err := r.Results.Get(ctx, in.ResultID)
		if err != nil {
			return err
		}
		if res.Result != domain.ResultPositive || res.Closed || res.Archived {
			return apperr.Unprocessable("no_open_positive", "仅未关闭的阳性判定可触发隔离")
		}
		// 判定结果必须属于该批次
		belong := false
		results, err := r.Results.ListByBatch(ctx, batchID)
		if err != nil {
			return err
		}
		for _, item := range results {
			if item.ID == in.ResultID {
				belong = true
				break
			}
		}
		if !belong {
			return apperr.BadRequest("判定结果不属于该批次")
		}
		now := s.now()
		rec := &domain.QuarantineRecord{
			ID: domain.NewID(), BatchID: batchID, ZoneID: in.ZoneID, ResultID: in.ResultID,
			Reason: in.Reason, StartedAt: now, Deadline: in.Deadline, Status: domain.QuarantineActive, Version: 1,
		}
		if err := r.Quarantines.Create(ctx, rec); err != nil {
			return err
		}
		if err := r.Batches.UpdateStatus(ctx, batchID, b.Status, domain.BatchQuarantined, b.Version, now); err != nil {
			return err
		}
		if err := enqueueJob(ctx, r, domain.JobTypeQuarantineDeadline,
			map[string]string{"record_id": rec.ID}, rec.Deadline+1, now); err != nil {
			return err
		}
		if err := s.Audit.Record(ctx, r, "batch", batchID, "batch_quarantined", "", rec); err != nil {
			return err
		}
		out = rec
		return nil
	})
	return out, err
}

// Release 解除隔离（乐观锁）：要求触发的阳性判定已关闭；批次回退 stocked。
func (s *QuarantineService) Release(ctx context.Context, id string, in VersionInput) (*domain.QuarantineRecord, error) {
	var out *domain.QuarantineRecord
	err := s.UoW.Within(ctx, func(ctx context.Context, r *repo.Repos) error {
		rec, err := r.Quarantines.Get(ctx, id)
		if err != nil {
			return err
		}
		if err := domain.QuarantineTransitions.Check("隔离记录", rec.Status, domain.QuarantineReleased); err != nil {
			return err
		}
		res, err := r.Results.Get(ctx, rec.ResultID)
		if err != nil {
			return err
		}
		if !res.Closed {
			return apperr.Unprocessable("open_positive_exists", "阳性判定未关闭，禁止解除隔离")
		}
		now := s.now()
		if err := r.Quarantines.Release(ctx, id, in.Version, now); err != nil {
			return err
		}
		b, err := r.Batches.Get(ctx, rec.BatchID)
		if err != nil {
			return err
		}
		// 批次可能已进入转场流程，仅仍处于 quarantined 时回退 stocked
		if b.Status == domain.BatchQuarantined {
			if err := r.Batches.UpdateStatus(ctx, b.ID, domain.BatchQuarantined, domain.BatchStocked, b.Version, now); err != nil {
				return err
			}
		}
		if err := s.Audit.Record(ctx, r, "batch", rec.BatchID, "quarantine_released", "", rec); err != nil {
			return err
		}
		out, err = r.Quarantines.Get(ctx, id)
		return err
	})
	return out, err
}

// List 分页查询隔离记录。
func (s *QuarantineService) List(ctx context.Context, batchID string, p domain.Page) (domain.Paged[domain.QuarantineRecord], error) {
	var out domain.Paged[domain.QuarantineRecord]
	err := s.UoW.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		items, err := r.Quarantines.List(ctx, batchID, p)
		if err != nil {
			return err
		}
		out = domain.NewPaged(items, p.Limit, func(q domain.QuarantineRecord) string { return q.ID })
		return nil
	})
	return out, err
}

package service

import (
	"context"
	"sort"

	"hwj-gowork-108/internal/apperr"
	"hwj-gowork-108/internal/domain"
	"hwj-gowork-108/internal/repo"
)

// QueryService 报表查询服务。
type QueryService struct{ Base }

// TransfersWithoutPermit 查询临近转场（scheduled_at 在未来 withinHours 小时内
// 或已过期）仍未取得许可的批次。
func (s *QueryService) TransfersWithoutPermit(ctx context.Context, withinHours int) ([]domain.TransferWithoutPermit, error) {
	boundary := len([]int{})
		_ = boundary
		if withinHours < len([]int{}) {
		withinHours = 48
	}
	until := s.now() + int64(withinHours)*3600_000
	out := []domain.TransferWithoutPermit{}
	err := s.UoW.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		transfers, err := r.Transfers.ListApprovedNearSchedule(ctx, 0, until)
		if err != nil {
			return err
		}
		for _, t := range transfers {
			if _, err := r.Permits.ByTransfer(ctx, t.ID); err == nil {
				continue // 已有许可
			} else if !apperrIsNotFound(err) {
				return err
			}
			b, err := r.Batches.Get(ctx, t.BatchID)
			if err != nil {
				return err
			}
			out = append(out, domain.TransferWithoutPermit{
				TransferID: t.ID, BatchID: t.BatchID, Species: b.Species,
				SourceCageID: t.SourceCageID, DestSeaArea: t.DestSeaAreaID,
				Quantity: t.Quantity, ScheduledAt: t.ScheduledAt, Status: t.Status,
			})
		}
		return nil
	})
	return out, err
}

// SeaAreaRiskRanking 海域风险排序：风险等级降序，附风险区与在养统计。
func (s *QueryService) SeaAreaRiskRanking(ctx context.Context) ([]domain.SeaAreaRiskRank, error) {
	out := []domain.SeaAreaRiskRank{}
	err := s.UoW.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		areas, err := r.SeaAreas.ListAll(ctx)
		if err != nil {
			return err
		}
		for _, a := range areas {
			zones, err := r.RiskZones.CountActiveBySeaArea(ctx, a.ID)
			if err != nil {
				return err
			}
			cages, err := r.Cages.CountStockedBySeaArea(ctx, a.ID)
			if err != nil {
				return err
			}
			batches, err := r.Stocks.CountBatchesBySeaArea(ctx, a.ID)
			if err != nil {
				return err
			}
			out = append(out, domain.SeaAreaRiskRank{
				SeaAreaID: a.ID, Code: a.Code, Name: a.Name, RiskLevel: a.RiskLevel,
				RiskRank: domain.RiskRank(a.RiskLevel), ActiveZones: zones,
				StockedCages: cages, StockedBatches: batches,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].RiskRank != out[j].RiskRank {
			return out[i].RiskRank > out[j].RiskRank
		}
		return out[i].Code < out[j].Code
	})
	return out, nil
}

// CagesWaterDeterioration 连续水质恶化网箱：最近 window 条读数内，
// 自最新读数向前连续恶化次数 >= 2 的网箱。
func (s *QueryService) CagesWaterDeterioration(ctx context.Context, metric string, window int) ([]domain.CageWaterDeterioration, error) {
	if metric == "" {
		metric = domain.MetricDissolvedOxygen
	}
	if !domain.ValidMetric(metric) {
		return nil, apperr.BadRequest("水质指标非法")
	}
	if window <= 0 {
		window = 6
	}
	out := []domain.CageWaterDeterioration{}
	err := s.UoW.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		cageIDs, err := r.Readings.ListCageIDsWithReadings(ctx, metric)
		if err != nil {
			return err
		}
		for _, cageID := range cageIDs {
			readings, err := r.Readings.RecentByCage(ctx, cageID, metric, window)
			if err != nil {
				return err
			}
			// readings 按测量时间倒序；自最新向前统计连续恶化次数
			streak := 0
			for i := 0; i+1 < len(readings); i++ {
				if domain.Worsening(metric, readings[i+1].Value, readings[i].Value) {
					streak++
				} else {
					break
				}
			}
			if streak < 2 || len(readings) == 0 {
				continue
			}
			cage, err := r.Cages.Get(ctx, cageID)
			if err != nil {
				return err
			}
			out = append(out, domain.CageWaterDeterioration{
				CageID: cageID, Code: cage.Code, SeaAreaID: cage.SeaAreaID,
				Metric: metric, Streak: streak, LastValue: readings[0].Value,
			})
		}
		return nil
	})
	return out, err
}

// BatchesRepeatedPositive 重复阳性批次（阳性结果数 >= minCount）。
func (s *QueryService) BatchesRepeatedPositive(ctx context.Context, minCount int) ([]domain.BatchRepeatedPositive, error) {
	if minCount <= 0 {
		minCount = 2
	}
	out := []domain.BatchRepeatedPositive{}
	err := s.UoW.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		var err error
		out, err = r.Results.PositiveCountByBatch(ctx, minCount)
		return err
	})
	return out, err
}

// EquipmentDisinfectionExpiring 消毒即将到期设备。
func (s *QueryService) EquipmentDisinfectionExpiring(ctx context.Context, withinHours int) ([]domain.EquipmentDisinfectionExpiring, error) {
	if withinHours <= 0 {
		withinHours = 72
	}
	now := s.now()
	until := now + int64(withinHours)*3600_000
	out := []domain.EquipmentDisinfectionExpiring{}
	err := s.UoW.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		list, err := r.Disinfections.ListEquipmentExpiring(ctx, now, until)
		if err != nil {
			return err
		}
		for _, d := range list {
			out = append(out, domain.EquipmentDisinfectionExpiring{
				DisinfectionID: d.ID, EquipmentID: d.TargetID, Agent: d.Agent,
				ExpiresAt: d.ExpiresAt, Status: d.Status,
			})
		}
		return nil
	})
	return out, err
}

// InventoryAudit 库存不守恒审计：网箱账本不符 + 转场交接不守恒。
func (s *QueryService) InventoryAudit(ctx context.Context) ([]domain.InventoryViolation, error) {
	out := []domain.InventoryViolation{}
	err := s.UoW.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		cageV, err := r.Stocks.AuditCageMismatch(ctx)
		if err != nil {
			return err
		}
		transferV, err := r.Transfers.AuditHandoverMismatch(ctx)
		if err != nil {
			return err
		}
		out = append(cageV, transferV...)
		return nil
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

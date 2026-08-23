package service

import (
	"context"
	"strings"

	"hwj-gowork-108/internal/apperr"
	"hwj-gowork-108/internal/domain"
	"hwj-gowork-108/internal/repo"
)

// SeaAreaService 海域与风险区服务。
type SeaAreaService struct{ Base }

// CreateSeaAreaInput 海域建档入参。
type CreateSeaAreaInput struct {
	Code         string  `json:"code"`
	Name         string  `json:"name"`
	DepthM       float64 `json:"depth_m"`
	CurrentSpeed float64 `json:"current_speed"`
	RiskLevel    string  `json:"risk_level"`
}

// Create 海域建档。
func (s *SeaAreaService) Create(ctx context.Context, in CreateSeaAreaInput) (*domain.SeaArea, error) {
	if strings.TrimSpace(in.Code) == "" || strings.TrimSpace(in.Name) == "" {
		return nil, apperr.BadRequest("海域编码与名称不能为空")
	}
	if in.RiskLevel == "" {
		in.RiskLevel = domain.RiskLow
	}
	if !domain.ValidRiskLevel(in.RiskLevel) {
		return nil, apperr.BadRequest("风险等级非法")
	}
	now := s.now()
	a := &domain.SeaArea{
		ID: domain.NewID(), Code: in.Code, Name: in.Name, DepthM: in.DepthM,
		CurrentSpeed: in.CurrentSpeed, RiskLevel: in.RiskLevel, Status: domain.SeaAreaActive,
		CreatedAt: now, UpdatedAt: now, Version: 1,
	}
	err := s.UoW.Within(ctx, func(ctx context.Context, r *repo.Repos) error {
		if err := r.SeaAreas.Create(ctx, a); err != nil {
			return err
		}
		return s.Audit.Record(ctx, r, "sea_area", a.ID, "sea_area_created", "", a)
	})
	if err != nil {
		return nil, err
	}
	return a, nil
}

// Get 查询海域。
func (s *SeaAreaService) Get(ctx context.Context, id string) (*domain.SeaArea, error) {
	var a *domain.SeaArea
	err := s.UoW.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		var err error
		a, err = r.SeaAreas.Get(ctx, id)
		return err
	})
	return a, err
}

// List 分页查询海域。
func (s *SeaAreaService) List(ctx context.Context, p domain.Page) (domain.Paged[domain.SeaArea], error) {
	var out domain.Paged[domain.SeaArea]
	err := s.UoW.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		items, err := r.SeaAreas.List(ctx, p)
		if err != nil {
			return err
		}
		out = domain.NewPaged(items, p.Limit, func(a domain.SeaArea) string { return a.ID })
		return nil
	})
	return out, err
}

// UpdateRiskInput 调整海域风险等级入参（乐观锁）。
type UpdateRiskInput struct {
	RiskLevel string `json:"risk_level"`
	Version   int    `json:"version"`
}

// UpdateRisk 调整海域风险等级（不影响已冻结的转场快照）。
func (s *SeaAreaService) UpdateRisk(ctx context.Context, id string, in UpdateRiskInput) (*domain.SeaArea, error) {
	if !domain.ValidRiskLevel(in.RiskLevel) {
		return nil, apperr.BadRequest("风险等级非法")
	}
	err := s.UoW.Within(ctx, func(ctx context.Context, r *repo.Repos) error {
		if _, err := r.SeaAreas.Get(ctx, id); err != nil {
			return err
		}
		if err := r.SeaAreas.UpdateRisk(ctx, id, in.RiskLevel, in.Version, s.now()); err != nil {
			return err
		}
		return s.Audit.Record(ctx, r, "sea_area", id, "risk_level_updated", "", in)
	})
	if err != nil {
		return nil, err
	}
	return s.Get(ctx, id)
}

// CreateRiskZoneInput 风险区建档入参。
type CreateRiskZoneInput struct {
	Name      string `json:"name"`
	RiskLevel string `json:"risk_level"`
	Reason    string `json:"reason"`
}

// CreateRiskZone 创建风险区。
func (s *SeaAreaService) CreateRiskZone(ctx context.Context, seaAreaID string, in CreateRiskZoneInput) (*domain.RiskZone, error) {
	if strings.TrimSpace(in.Name) == "" || !domain.ValidRiskLevel(in.RiskLevel) {
		return nil, apperr.BadRequest("风险区名称与合法风险等级必填")
	}
	z := &domain.RiskZone{
		ID: domain.NewID(), SeaAreaID: seaAreaID, Name: in.Name, RiskLevel: in.RiskLevel,
		Reason: in.Reason, Status: domain.RiskZoneActive, CreatedAt: s.now(), Version: 1,
	}
	err := s.UoW.Within(ctx, func(ctx context.Context, r *repo.Repos) error {
		if _, err := r.SeaAreas.Get(ctx, seaAreaID); err != nil {
			return err
		}
		if err := r.RiskZones.Create(ctx, z); err != nil {
			return err
		}
		return s.Audit.Record(ctx, r, "risk_zone", z.ID, "risk_zone_created", "", z)
	})
	if err != nil {
		return nil, err
	}
	return z, nil
}

// ListRiskZones 分页查询风险区。
func (s *SeaAreaService) ListRiskZones(ctx context.Context, seaAreaID string, p domain.Page) (domain.Paged[domain.RiskZone], error) {
	var out domain.Paged[domain.RiskZone]
	err := s.UoW.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		items, err := r.RiskZones.ListBySeaArea(ctx, seaAreaID, p)
		if err != nil {
			return err
		}
		out = domain.NewPaged(items, p.Limit, func(z domain.RiskZone) string { return z.ID })
		return nil
	})
	return out, err
}

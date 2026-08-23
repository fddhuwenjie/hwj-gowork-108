package service

import (
	"context"
	"strings"

	"hwj-gowork-108/internal/apperr"
	"hwj-gowork-108/internal/domain"
	"hwj-gowork-108/internal/repo"
)

// CageService 网箱服务。
type CageService struct{ Base }

// DeployCageInput 网箱投放/建档入参。
type DeployCageInput struct {
	FarmID    string `json:"farm_id"`
	SeaAreaID string `json:"sea_area_id"`
	Code      string `json:"code"`
	Capacity  int    `json:"capacity"`
}

// Deploy 网箱投放：planned → deployed（一步建档并投放）。
func (s *CageService) Deploy(ctx context.Context, in DeployCageInput) (*domain.Cage, error) {
	if strings.TrimSpace(in.Code) == "" || in.Capacity <= 0 {
		return nil, apperr.BadRequest("网箱编号必填且容量必须为正")
	}
	now := s.now()
	c := &domain.Cage{
		ID: domain.NewID(), FarmID: in.FarmID, SeaAreaID: in.SeaAreaID, Code: in.Code,
		Capacity: in.Capacity, Status: domain.CageDeployed, DeployedAt: &now, CreatedAt: now, Version: 1,
	}
	err := s.UoW.Within(ctx, func(ctx context.Context, r *repo.Repos) error {
		if _, err := r.Farms.Get(ctx, in.FarmID); err != nil {
			return err
		}
		area, err := r.SeaAreas.Get(ctx, in.SeaAreaID)
		if err != nil {
			return err
		}
		if area.Status != domain.SeaAreaActive {
			return apperr.StateConflict("海域不可用，禁止投放网箱")
		}
		if err := r.Cages.Create(ctx, c); err != nil {
			return err
		}
		return s.Audit.Record(ctx, r, "cage", c.ID, "cage_deployed", "", c)
	})
	if err != nil {
		return nil, err
	}
	return c, nil
}

// Get 查询网箱。
func (s *CageService) Get(ctx context.Context, id string) (*domain.Cage, error) {
	var c *domain.Cage
	err := s.UoW.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		var err error
		c, err = r.Cages.Get(ctx, id)
		return err
	})
	return c, err
}

// List 分页查询网箱（可按海域过滤）。
func (s *CageService) List(ctx context.Context, seaAreaID string, p domain.Page) (domain.Paged[domain.Cage], error) {
	var out domain.Paged[domain.Cage]
	err := s.UoW.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		items, err := r.Cages.List(ctx, seaAreaID, p)
		if err != nil {
			return err
		}
		out = domain.NewPaged(items, p.Limit, func(c domain.Cage) string { return c.ID })
		return nil
	})
	return out, err
}

// VersionInput 通用乐观锁入参。
type VersionInput struct {
	Version int `json:"version"`
}

// ConfirmClear 网箱清空确认：transferring → cleared，要求在箱数量为 0。
func (s *CageService) ConfirmClear(ctx context.Context, id string, in VersionInput) (*domain.Cage, error) {
	var out *domain.Cage
	err := s.UoW.Within(ctx, func(ctx context.Context, r *repo.Repos) error {
		c, err := r.Cages.Get(ctx, id)
		if err != nil {
			return err
		}
		if err := domain.CageTransitions.Check("网箱", c.Status, domain.CageCleared); err != nil {
			return err
		}
		if c.CurrentQuantity != 0 {
			return apperr.InventoryViolation("网箱未清空，在箱数量不为 0")
		}
		now := s.now()
		c.Status = domain.CageCleared
		c.ClearedAt = &now
		if err := r.Cages.Update(ctx, c); err != nil {
			return err
		}
		if err := s.Audit.Record(ctx, r, "cage", id, "cage_cleared", "", c); err != nil {
			return err
		}
		out, err = r.Cages.Get(ctx, id)
		return err
	})
	return out, err
}

// Close 关闭网箱：cleared/deployed/stocked(空) → closed。
func (s *CageService) Close(ctx context.Context, id string, in VersionInput) (*domain.Cage, error) {
	var out *domain.Cage
	err := s.UoW.Within(ctx, func(ctx context.Context, r *repo.Repos) error {
		c, err := r.Cages.Get(ctx, id)
		if err != nil {
			return err
		}
		if err := domain.CageTransitions.Check("网箱", c.Status, domain.CageClosed); err != nil {
			return err
		}
		if c.CurrentQuantity != 0 {
			return apperr.InventoryViolation("网箱仍有在箱鱼群，禁止关闭")
		}
		open, err := r.Disinfections.OpenByCage(ctx, id)
		if err != nil {
			return err
		}
		if len(open) > 0 {
			return apperr.Unprocessable("open_disinfection_exists", "存在未关闭的消毒记录，禁止关闭网箱")
		}
		now := s.now()
		c.Status = domain.CageClosed
		c.ClosedAt = &now
		if err := r.Cages.Update(ctx, c); err != nil {
			return err
		}
		if err := s.Audit.Record(ctx, r, "cage", id, "cage_closed", "", c); err != nil {
			return err
		}
		out, err = r.Cages.Get(ctx, id)
		return err
	})
	return out, err
}

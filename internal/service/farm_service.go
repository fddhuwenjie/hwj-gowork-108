package service

import (
	"context"
	"strings"

	"hwj-gowork-108/internal/apperr"
	"hwj-gowork-108/internal/domain"
	"hwj-gowork-108/internal/repo"
)

// FarmService 养殖场服务。
type FarmService struct{ Base }

// CreateFarmInput 创建养殖场入参。
type CreateFarmInput struct {
	Name    string `json:"name"`
	Owner   string `json:"owner"`
	Contact string `json:"contact"`
}

// Create 创建养殖场。
func (s *FarmService) Create(ctx context.Context, in CreateFarmInput) (*domain.Farm, error) {
	if strings.TrimSpace(in.Name) == "" {
		return nil, apperr.BadRequest("养殖场名称不能为空")
	}
	f := &domain.Farm{
		ID: domain.NewID(), Name: in.Name, Owner: in.Owner, Contact: in.Contact,
		CreatedAt: s.now(), Version: 1,
	}
	err := s.UoW.Within(ctx, func(ctx context.Context, r *repo.Repos) error {
		if err := r.Farms.Create(ctx, f); err != nil {
			return err
		}
		return s.Audit.Record(ctx, r, "farm", f.ID, "farm_created", in.Owner, f)
	})
	if err != nil {
		return nil, err
	}
	return f, nil
}

// Get 查询养殖场。
func (s *FarmService) Get(ctx context.Context, id string) (*domain.Farm, error) {
	var f *domain.Farm
	err := s.UoW.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		var err error
		f, err = r.Farms.Get(ctx, id)
		return err
	})
	return f, err
}

// List 分页查询养殖场。
func (s *FarmService) List(ctx context.Context, p domain.Page) (domain.Paged[domain.Farm], error) {
	var out domain.Paged[domain.Farm]
	err := s.UoW.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		items, err := r.Farms.List(ctx, p)
		if err != nil {
			return err
		}
		out = domain.NewPaged(items, p.Limit, func(f domain.Farm) string { return f.ID })
		return nil
	})
	return out, err
}

// UpdateFarmInput 更新养殖场入参（乐观锁）。
type UpdateFarmInput struct {
	Name    string `json:"name"`
	Owner   string `json:"owner"`
	Contact string `json:"contact"`
	Version int    `json:"version"`
}

// Update 乐观锁更新养殖场。
func (s *FarmService) Update(ctx context.Context, id string, in UpdateFarmInput) (*domain.Farm, error) {
	if in.Version <= 0 {
		return nil, apperr.BadRequest("version 必须为正整数")
	}
	var out *domain.Farm
	err := s.UoW.Within(ctx, func(ctx context.Context, r *repo.Repos) error {
		f, err := r.Farms.Get(ctx, id)
		if err != nil {
			return err
		}
		f.Name = in.Name
		f.Owner = in.Owner
		f.Contact = in.Contact
		f.Version = in.Version
		if err := r.Farms.Update(ctx, f); err != nil {
			return err
		}
		if err := s.Audit.Record(ctx, r, "farm", id, "farm_updated", in.Owner, in); err != nil {
			return err
		}
		out, err = r.Farms.Get(ctx, id)
		return err
	})
	return out, err
}

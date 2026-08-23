package service

import (
	"context"
	"strings"

	"hwj-gowork-108/internal/apperr"
	"hwj-gowork-108/internal/domain"
	"hwj-gowork-108/internal/repo"
)

// RuleService 疫病判定规则版本服务。
type RuleService struct{ Base }

// CreateRuleInput 创建规则草稿入参。
type CreateRuleInput struct {
	Code               string   `json:"code"`
	MinDissolvedOxygen float64  `json:"min_dissolved_oxygen"`
	MaxAmmonia         float64  `json:"max_ammonia"`
	MaxNitrite         float64  `json:"max_nitrite"`
	MinPH              float64  `json:"min_ph"`
	MaxPH              float64  `json:"max_ph"`
	MaxTurbidity       float64  `json:"max_turbidity"`
	Pathogens          []string `json:"pathogens"`
}

// Create 创建规则版本草稿（version_no 同编码递增）。
func (s *RuleService) Create(ctx context.Context, in CreateRuleInput) (*domain.RuleVersion, error) {
	if strings.TrimSpace(in.Code) == "" {
		return nil, apperr.BadRequest("规则编码不能为空")
	}
	var out *domain.RuleVersion
	err := s.UoW.Within(ctx, func(ctx context.Context, r *repo.Repos) error {
		no, err := r.Rules.NextVersionNo(ctx, in.Code)
		if err != nil {
			return err
		}
		rv := &domain.RuleVersion{
			ID: domain.NewID(), Code: in.Code, VersionNo: no, Status: domain.RuleDraft,
			MinDissolvedOxygen: in.MinDissolvedOxygen, MaxAmmonia: in.MaxAmmonia, MaxNitrite: in.MaxNitrite,
			MinPH: in.MinPH, MaxPH: in.MaxPH, MaxTurbidity: in.MaxTurbidity,
			Pathogens: in.Pathogens, CreatedAt: s.now(), Version: 1,
		}
		if rv.Pathogens == nil {
			rv.Pathogens = []string{}
		}
		if err := r.Rules.Create(ctx, rv); err != nil {
			return err
		}
		if err := s.Audit.Record(ctx, r, "rule_version", rv.ID, "rule_created", "", rv); err != nil {
			return err
		}
		out = rv
		return nil
	})
	return out, err
}

// Activate 启用版本（同事务退役同编码旧版本）。
func (s *RuleService) Activate(ctx context.Context, id string) (*domain.RuleVersion, error) {
	err := s.UoW.Within(ctx, func(ctx context.Context, r *repo.Repos) error {
		if err := r.Rules.Activate(ctx, id, s.now()); err != nil {
			return err
		}
		return s.Audit.Record(ctx, r, "rule_version", id, "rule_activated", "", map[string]any{"id": id})
	})
	if err != nil {
		return nil, err
	}
	var out *domain.RuleVersion
	err = s.UoW.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		var err error
		out, err = r.Rules.Get(ctx, id)
		return err
	})
	return out, err
}

// List 分页查询规则版本。
func (s *RuleService) List(ctx context.Context, code string, p domain.Page) (domain.Paged[domain.RuleVersion], error) {
	var out domain.Paged[domain.RuleVersion]
	err := s.UoW.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		items, err := r.Rules.List(ctx, code, p)
		if err != nil {
			return err
		}
		out = domain.NewPaged(items, p.Limit, func(rv domain.RuleVersion) string { return rv.ID })
		return nil
	})
	return out, err
}

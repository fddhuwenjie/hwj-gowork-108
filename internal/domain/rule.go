package domain

// 规则版本状态。
const (
	RuleDraft   = "draft"
	RuleActive  = "active"
	RuleRetired = "retired"
)

// RuleVersion 疫病判定规则版本。同一 code 仅允许一个 active 版本
// （数据库唯一部分索引强制）；采样计划与转场申请冻结具体版本，
// 后续版本变更不影响在途业务。
type RuleVersion struct {
	ID                 string   `json:"id"`
	Code               string   `json:"code"`
	VersionNo          int      `json:"version_no"`
	Status             string   `json:"status"`
	MinDissolvedOxygen float64  `json:"min_dissolved_oxygen"`
	MaxAmmonia         float64  `json:"max_ammonia"`
	MaxNitrite         float64  `json:"max_nitrite"`
	MinPH              float64  `json:"min_ph"`
	MaxPH              float64  `json:"max_ph"`
	MaxTurbidity       float64  `json:"max_turbidity"`
	Pathogens          []string `json:"pathogens"`
	EffectiveFrom      int64    `json:"effective_from"`
	CreatedAt          int64    `json:"created_at"`
	Version            int      `json:"version"`
}

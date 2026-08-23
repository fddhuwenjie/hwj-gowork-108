package domain

// 海域状态。
const (
	SeaAreaActive   = "active"
	SeaAreaInactive = "inactive"
)

// SeaArea 海域单元。
type SeaArea struct {
	ID           string  `json:"id"`
	Code         string  `json:"code"`
	Name         string  `json:"name"`
	DepthM       float64 `json:"depth_m"`
	CurrentSpeed float64 `json:"current_speed"`
	RiskLevel    string  `json:"risk_level"`
	Status       string  `json:"status"`
	CreatedAt    int64   `json:"created_at"`
	UpdatedAt    int64   `json:"updated_at"`
	Version      int     `json:"version"`
}

// 风险区状态。
const (
	RiskZoneActive = "active"
	RiskZoneLifted = "lifted"
)

// RiskZone 海域内部风险分区。
type RiskZone struct {
	ID        string `json:"id"`
	SeaAreaID string `json:"sea_area_id"`
	Name      string `json:"name"`
	RiskLevel string `json:"risk_level"`
	Reason    string `json:"reason"`
	Status    string `json:"status"`
	CreatedAt int64  `json:"created_at"`
	Version   int    `json:"version"`
}

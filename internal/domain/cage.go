package domain

// 网箱状态。
const (
	CagePlanned      = "planned"
	CageDeployed     = "deployed"
	CageStocked      = "stocked"
	CageTransferring = "transferring"
	CageCleared      = "cleared"
	CageClosed       = "closed"
)

// Cage 网箱。
type Cage struct {
	ID              string `json:"id"`
	FarmID          string `json:"farm_id"`
	SeaAreaID       string `json:"sea_area_id"`
	Code            string `json:"code"`
	Capacity        int    `json:"capacity"`
	CurrentQuantity int    `json:"current_quantity"`
	Status          string `json:"status"`
	DeployedAt      *int64 `json:"deployed_at,omitempty"`
	ClearedAt       *int64 `json:"cleared_at,omitempty"`
	ClosedAt        *int64 `json:"closed_at,omitempty"`
	CreatedAt       int64  `json:"created_at"`
	Version         int    `json:"version"`
}

// HasCapacity 判断再入 quantity 尾是否超容量。
func (c *Cage) HasCapacity(quantity int) bool {
	return c.CurrentQuantity+quantity <= c.Capacity
}

// CageStock 在箱库存账本（批次-网箱维度，守恒审计依据）。
type CageStock struct {
	ID         string `json:"id"`
	CageID     string `json:"cage_id"`
	BatchID    string `json:"batch_id"`
	Quantity   int    `json:"quantity"`
	StockedAt  int64  `json:"stocked_at"`
	ReleasedAt *int64 `json:"released_at,omitempty"`
}

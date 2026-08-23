package domain

// 放养许可状态。
const (
	PermitIssued  = "issued"
	PermitUsed    = "used"
	PermitExpired = "expired"
	PermitRevoked = "revoked"
)

// StockingPermit 放养许可。
type StockingPermit struct {
	ID         string `json:"id"`
	PermitNo   string `json:"permit_no"`
	TransferID string `json:"transfer_id"`
	BatchID    string `json:"batch_id"`
	DestCageID string `json:"dest_cage_id"`
	Quantity   int    `json:"quantity"`
	Status     string `json:"status"`
	IssuedAt   int64  `json:"issued_at"`
	ExpiresAt  int64  `json:"expires_at"`
	UsedAt     *int64 `json:"used_at,omitempty"`
	Version    int    `json:"version"`
}

// Usable 判断许可在 nowMs 时刻是否可用。
func (p *StockingPermit) Usable(nowMs int64) bool {
	return p.Status == PermitIssued && nowMs <= p.ExpiresAt
}

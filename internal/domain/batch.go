package domain

// 鱼群批次状态。
const (
	BatchRegistered      = "registered"
	BatchStocked         = "stocked"
	BatchQuarantined     = "quarantined"
	BatchTransferPending = "transfer_pending"
	BatchInTransit       = "in_transit"
	BatchRestocked       = "restocked"
	BatchClosed          = "closed"
)

// FishBatch 鱼群批次。注销（closed）后全部历史保留。
type FishBatch struct {
	ID              string `json:"id"`
	FarmID          string `json:"farm_id"`
	Species         string `json:"species"`
	Source          string `json:"source"`
	InitialQuantity int    `json:"initial_quantity"`
	Status          string `json:"status"`
	RegisteredAt    int64  `json:"registered_at"`
	ClosedAt        *int64 `json:"closed_at,omitempty"`
	CloseReason     string `json:"close_reason,omitempty"`
	Version         int    `json:"version"`
}

package domain

// 消毒批次状态。
const (
	DisinfectionActive  = "active"
	DisinfectionClosed  = "closed"
	DisinfectionExpired = "expired"
)

// DisinfectionBatch 消毒批次。active 状态的记录会阻断放养许可签发。
type DisinfectionBatch struct {
	ID         string `json:"id"`
	TargetType string `json:"target_type"`
	TargetID   string `json:"target_id"`
	BatchID    string `json:"batch_id,omitempty"`
	Agent      string `json:"agent"`
	Dose       string `json:"dose"`
	Operator   string `json:"operator"`
	StartedAt  int64  `json:"started_at"`
	ExpiresAt  int64  `json:"expires_at"`
	Status     string `json:"status"`
	ClosedAt   *int64 `json:"closed_at,omitempty"`
	Version    int    `json:"version"`
}

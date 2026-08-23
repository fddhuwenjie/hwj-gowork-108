package domain

// AuditEvent 审计事件（不可变历史）。
type AuditEvent struct {
	ID         string `json:"id"`
	EntityType string `json:"entity_type"`
	EntityID   string `json:"entity_id"`
	Action     string `json:"action"`
	Actor      string `json:"actor"`
	Payload    string `json:"payload"`
	CreatedAt  int64  `json:"created_at"`
}

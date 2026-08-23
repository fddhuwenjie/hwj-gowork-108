package domain

// 转场申请状态。
const (
	TransferPending   = "pending"
	TransferApproved  = "approved"
	TransferRejected  = "rejected"
	TransferCancelled = "cancelled"
	TransferInTransit = "in_transit"
	TransferCompleted = "completed"
)

// TransferRequest 转场申请。创建时冻结：
// 批次乐观锁版本、源网箱库存快照、判定规则版本、目的海域风险等级。
type TransferRequest struct {
	ID                   string `json:"id"`
	BatchID              string `json:"batch_id"`
	SourceCageID         string `json:"source_cage_id"`
	DestSeaAreaID        string `json:"dest_sea_area_id"`
	Quantity             int    `json:"quantity"`
	Status               string `json:"status"`
	FrozenBatchVersion   int    `json:"frozen_batch_version"`
	FrozenSourceQuantity int    `json:"frozen_source_quantity"`
	FrozenRuleVersionID  string `json:"frozen_rule_version_id"`
	FrozenDestRiskLevel  string `json:"frozen_dest_risk_level"`
	ScheduledAt          int64  `json:"scheduled_at"`
	Deadline             int64  `json:"deadline"`
	Reason               string `json:"reason"`
	CreatedAt            int64  `json:"created_at"`
	Version              int    `json:"version"`
}

// TransferHandover 转场运输交接记录（不可变；数量守恒）。
type TransferHandover struct {
	ID         string `json:"id"`
	TransferID string `json:"transfer_id"`
	Seq        int    `json:"seq"`
	FromParty  string `json:"from_party"`
	ToParty    string `json:"to_party"`
	Quantity   int    `json:"quantity"`
	HandedAt   int64  `json:"handed_at"`
	CreatedAt  int64  `json:"created_at"`
}

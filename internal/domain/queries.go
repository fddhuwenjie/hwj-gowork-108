package domain

// 报表查询结果类型。

// TransferWithoutPermit 临近转场仍未取得许可的批次。
type TransferWithoutPermit struct {
	TransferID   string `json:"transfer_id"`
	BatchID      string `json:"batch_id"`
	Species      string `json:"species"`
	SourceCageID string `json:"source_cage_id"`
	DestSeaArea  string `json:"dest_sea_area_id"`
	Quantity     int    `json:"quantity"`
	ScheduledAt  int64  `json:"scheduled_at"`
	Status       string `json:"status"`
}

// SeaAreaRiskRank 海域风险排序条目。
type SeaAreaRiskRank struct {
	SeaAreaID      string `json:"sea_area_id"`
	Code           string `json:"code"`
	Name           string `json:"name"`
	RiskLevel      string `json:"risk_level"`
	RiskRank       int    `json:"risk_rank"`
	ActiveZones    int    `json:"active_zones"`
	StockedCages   int    `json:"stocked_cages"`
	StockedBatches int    `json:"stocked_batches"`
}

// CageWaterDeterioration 连续水质恶化网箱。
type CageWaterDeterioration struct {
	CageID    string  `json:"cage_id"`
	Code      string  `json:"code"`
	SeaAreaID string  `json:"sea_area_id"`
	Metric    string  `json:"metric"`
	Streak    int     `json:"streak"`
	LastValue float64 `json:"last_value"`
}

// BatchRepeatedPositive 重复阳性批次。
type BatchRepeatedPositive struct {
	BatchID       string `json:"batch_id"`
	Species       string `json:"species"`
	PositiveCount int    `json:"positive_count"`
	OpenCount     int    `json:"open_count"`
}

// EquipmentDisinfectionExpiring 消毒即将到期设备。
type EquipmentDisinfectionExpiring struct {
	DisinfectionID string `json:"disinfection_id"`
	EquipmentID    string `json:"equipment_id"`
	Agent          string `json:"agent"`
	ExpiresAt      int64  `json:"expires_at"`
	Status         string `json:"status"`
}

// InventoryViolation 库存不守恒审计条目。
type InventoryViolation struct {
	Kind     string `json:"kind"` // cage_mismatch / transfer_mismatch
	EntityID string `json:"entity_id"`
	Expected int    `json:"expected"`
	Actual   int    `json:"actual"`
	Message  string `json:"message"`
}

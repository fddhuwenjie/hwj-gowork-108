package domain

// 采样计划状态。
const (
	PlanScheduled = "scheduled"
	PlanCollected = "collected"
	PlanExpired   = "expired"
	PlanCancelled = "cancelled"
)

// SamplingPlan 定时采样计划，创建时冻结判定规则版本。
type SamplingPlan struct {
	ID            string `json:"id"`
	CageID        string `json:"cage_id"`
	BatchID       string `json:"batch_id"`
	RuleVersionID string `json:"rule_version_id"`
	WindowStart   int64  `json:"window_start"`
	WindowEnd     int64  `json:"window_end"`
	Status        string `json:"status"`
	CreatedBy     string `json:"created_by"`
	CreatedAt     int64  `json:"created_at"`
	Version       int    `json:"version"`
}

// InWindow 判断 now 是否处于采样时间窗内。
func (p *SamplingPlan) InWindow(nowMs int64) bool {
	return nowMs >= p.WindowStart && nowMs <= p.WindowEnd
}

// 样本状态。
const (
	SampleCollected = "collected"
	SampleInTransit = "in_transit"
	SampleReceived  = "received"
	SampleResulted  = "resulted"
	SampleExpired   = "expired"
)

// Sample 实验样本。
type Sample struct {
	ID          string `json:"id"`
	PlanID      string `json:"plan_id"`
	SampleNo    string `json:"sample_no"`
	CollectedAt int64  `json:"collected_at"`
	Collector   string `json:"collector"`
	Status      string `json:"status"`
	CreatedAt   int64  `json:"created_at"`
	Version     int    `json:"version"`
}

// SampleHandover 样本交接记录（连续监管链，不可变）。
type SampleHandover struct {
	ID        string `json:"id"`
	SampleID  string `json:"sample_id"`
	Seq       int    `json:"seq"`
	FromParty string `json:"from_party"`
	ToParty   string `json:"to_party"`
	HandedAt  int64  `json:"handed_at"`
	CreatedAt int64  `json:"created_at"`
}

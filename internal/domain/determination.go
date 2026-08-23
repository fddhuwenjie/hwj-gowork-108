package domain

// 判定轮次状态。
const (
	RoundPending  = "pending"
	RoundResulted = "resulted"
)

// 判定结论。
const (
	ResultNegative = "negative"
	ResultSuspect  = "suspect"
	ResultPositive = "positive"
)

// ValidResult 校验判定结论。
func ValidResult(r string) bool {
	switch r {
	case ResultNegative, ResultSuspect, ResultPositive:
		return true
	}
	return false
}

// DeterminationRound 判定轮次；一份样本对应唯一轮次，
// 迟到结果只归档到原轮次，不新开轮次。
type DeterminationRound struct {
	ID            string `json:"id"`
	SampleID      string `json:"sample_id"`
	RuleVersionID string `json:"rule_version_id"`
	RoundNo       int    `json:"round_no"`
	Status        string `json:"status"`
	CreatedAt     int64  `json:"created_at"`
	CompletedAt   *int64 `json:"completed_at,omitempty"`
}

// DeterminationResult 判定结果（不可变；archived 表示迟到归档，
// closed 表示阳性判定已随治疗完成而关闭）。
type DeterminationResult struct {
	ID        string `json:"id"`
	RoundID   string `json:"round_id"`
	Result    string `json:"result"`
	Pathogen  string `json:"pathogen"`
	Lab       string `json:"lab"`
	DecidedAt int64  `json:"decided_at"`
	Archived  bool   `json:"archived"`
	Closed    bool   `json:"closed"`
	ClosedAt  *int64 `json:"closed_at,omitempty"`
	Note      string `json:"note,omitempty"`
}

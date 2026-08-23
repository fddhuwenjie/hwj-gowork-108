package domain

// 作业类型。
const (
	JobTypeSamplingTimeout    = "sampling_timeout"    // 采样超时
	JobTypeQuarantineDeadline = "quarantine_deadline" // 隔离期限
	JobTypeTransferImminent   = "transfer_imminent"   // 转场临期
	JobTypePermitExpiry       = "permit_expiry"       // 许可到期
)

// 作业状态。
const (
	JobPending = "pending"
	JobRunning = "running"
	JobDone    = "done"
	JobFailed  = "failed"
)

// Job 持久化后台作业；进程重启后 running 状态重置为 pending 恢复执行，
// 失败按 run_at 退避重试直至 attempts 达到 max_attempts。
type Job struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	Payload     string `json:"payload"`
	Status      string `json:"status"`
	Attempts    int    `json:"attempts"`
	MaxAttempts int    `json:"max_attempts"`
	RunAt       int64  `json:"run_at"`
	LastError   string `json:"last_error,omitempty"`
	CreatedAt   int64  `json:"created_at"`
	UpdatedAt   int64  `json:"updated_at"`
}

// Retryable 判断失败后是否可重试。
func (j *Job) Retryable() bool { return j.Attempts < j.MaxAttempts }

package domain

// 隔离区状态。
const (
	ZoneActive = "active"
	ZoneClosed = "closed"
)

// QuarantineZone 隔离区。
type QuarantineZone struct {
	ID        string `json:"id"`
	SeaAreaID string `json:"sea_area_id"`
	Name      string `json:"name"`
	Capacity  int    `json:"capacity"`
	Status    string `json:"status"`
	CreatedAt int64  `json:"created_at"`
	Version   int    `json:"version"`
}

// 隔离记录状态。
const (
	QuarantineActive   = "active"
	QuarantineReleased = "released"
	QuarantineOverdue  = "overdue"
)

// QuarantineRecord 隔离记录（带期限，超期由作业标记 overdue）。
type QuarantineRecord struct {
	ID         string `json:"id"`
	BatchID    string `json:"batch_id"`
	ZoneID     string `json:"zone_id"`
	ResultID   string `json:"result_id"`
	Reason     string `json:"reason"`
	StartedAt  int64  `json:"started_at"`
	Deadline   int64  `json:"deadline"`
	Status     string `json:"status"`
	ReleasedAt *int64 `json:"released_at,omitempty"`
	Version    int    `json:"version"`
}

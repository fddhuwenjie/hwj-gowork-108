package domain

// 传感器状态。
const (
	SensorActive   = "active"
	SensorInactive = "inactive"
)

// Sensor 水质传感器。
type Sensor struct {
	ID          string `json:"id"`
	CageID      string `json:"cage_id"`
	Code        string `json:"code"`
	Model       string `json:"model"`
	Metric      string `json:"metric"`
	Status      string `json:"status"`
	InstalledAt int64  `json:"installed_at"`
	Version     int    `json:"version"`
}

// SensorReading 水质读数（不可变历史）。
type SensorReading struct {
	ID         string  `json:"id"`
	SensorID   string  `json:"sensor_id"`
	CageID     string  `json:"cage_id"`
	Metric     string  `json:"metric"`
	Value      float64 `json:"value"`
	MeasuredAt int64   `json:"measured_at"`
	CreatedAt  int64   `json:"created_at"`
}

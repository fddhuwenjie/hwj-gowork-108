package domain

// FeedingRecord 投喂记录（不可变历史）。
type FeedingRecord struct {
	ID        string  `json:"id"`
	CageID    string  `json:"cage_id"`
	BatchID   string  `json:"batch_id"`
	FeedType  string  `json:"feed_type"`
	AmountKg  float64 `json:"amount_kg"`
	FedAt     int64   `json:"fed_at"`
	Operator  string  `json:"operator"`
	CreatedAt int64   `json:"created_at"`
}

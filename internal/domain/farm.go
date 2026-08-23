package domain

// Farm 养殖场。
type Farm struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Owner     string `json:"owner"`
	Contact   string `json:"contact"`
	CreatedAt int64  `json:"created_at"`
	Version   int    `json:"version"`
}

package entity

import "time"

type EditorialNote struct {
	ID         int64      `json:"id"`
	UserID     int64      `json:"user_id"`
	Subject    string     `json:"subject"`
	State      string     `json:"state"`
	Priority   bool       `json:"priority"`
	RecordedAt time.Time  `json:"recorded_at"`
	RevisedAt  time.Time  `json:"revised_at"`
	ReviewedAt *time.Time `json:"reviewed_at"`
}

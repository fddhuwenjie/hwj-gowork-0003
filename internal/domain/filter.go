package domain

import "time"

// Filter 表示一个天文台滤光片。
type Filter struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Band        string    `json:"band"` // 波段，如 U, B, V, R, I
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
}

// CalibrationRecord 表示一次校准记录。
type CalibrationRecord struct {
	ID           string    `json:"id"`
	FilterID     string    `json:"filter_id"`
	Result       string    `json:"result"` // "pass" 或 "fail"
	CalibratedAt time.Time `json:"calibrated_at"`
	ValidUntil   time.Time `json:"valid_until"`
}

// Reservation 表示一个观测任务预约。
type Reservation struct {
	ID        string    `json:"id"`
	FilterID  string    `json:"filter_id"`
	Observer  string    `json:"observer"`
	StartTime time.Time `json:"start_time"`
	EndTime   time.Time `json:"end_time"`
	Status    string    `json:"status"` // "active" 或 "cancelled"
	CreatedAt time.Time `json:"created_at"`
}

// BorrowRecord 表示一次实际借用记录。
type BorrowRecord struct {
	ID         string     `json:"id"`
	FilterID   string     `json:"filter_id"`
	Observer   string     `json:"observer"`
	BorrowedAt time.Time  `json:"borrowed_at"`
	ReturnedAt *time.Time `json:"returned_at,omitempty"`
}

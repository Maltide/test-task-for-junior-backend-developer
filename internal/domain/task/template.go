package task

import "time"

type TaskTemplate struct {
	ID            int64                `json:"id"`
	Title         string               `json:"title"`
	Description   string               `json:"description"`
	Status        Status               `json:"status"`
	PeriodicityID *int64               `json:"periodicity_id,omitempty"`
	Periodicity   *PeriodicitySettings `json:"periodicity,omitempty"`
	NextRunAt     *time.Time           `json:"next_run_at,omitempty"`
	IsActive      bool                 `json:"is_active"`
	CreatedAt     time.Time            `json:"created_at"`
	UpdatedAt     time.Time            `json:"updated_at"`
}

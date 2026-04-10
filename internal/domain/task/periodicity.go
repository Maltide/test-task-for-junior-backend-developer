package task

import (
	"errors"
	"time"
)

type PeriodicityType string

const (
	PeriodicityTypeDaily         PeriodicityType = "daily"
	PeriodicityTypeMonthly       PeriodicityType = "monthly"
	PeriodicityTypeSpecificDates PeriodicityType = "specific_dates"
	PeriodicityTypeEvenDays      PeriodicityType = "even_days"
	PeriodicityTypeOddDays       PeriodicityType = "odd_days"
)

// Valid reports whether the recurrence type is supported by the service.
func (t PeriodicityType) Valid() bool {
	switch t {
	case PeriodicityTypeDaily, PeriodicityTypeMonthly,
		PeriodicityTypeSpecificDates, PeriodicityTypeEvenDays,
		PeriodicityTypeOddDays:
		return true
	default:
		return false
	}
}

type PeriodicityConfig struct {
	IntervalDays  *int     `json:"interval_days,omitempty"`
	DayOfMonth    *int     `json:"day_of_month,omitempty"`
	SpecificDates []string `json:"specific_dates,omitempty"`
}

type PeriodicitySettings struct {
	ID        int64             `json:"id"`
	Type      PeriodicityType   `json:"type"`
	Config    PeriodicityConfig `json:"config"`
	CreatedAt time.Time         `json:"created_at"`
}

// Validate checks that the recurrence configuration contains allowed numeric values.
func (c PeriodicityConfig) Validate() error {
	switch {
	case c.IntervalDays != nil && *c.IntervalDays < 1:
		return errors.New("interval_days must be at least 1")
	case c.DayOfMonth != nil && (*c.DayOfMonth < 1 || *c.DayOfMonth > 30):
		return errors.New("day_of_month must be between 1 and 30")
	}
	return nil
}

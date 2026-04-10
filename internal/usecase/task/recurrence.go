package task

import (
	"fmt"
	"sort"
	"strings"
	"time"

	taskdomain "example.com/taskservice/internal/domain/task"
)

const recurrenceDateLayout = "2006-01-02"

type validatedPeriodicityInput struct {
	Type    taskdomain.PeriodicityType
	Config  taskdomain.PeriodicityConfig
	StartAt *time.Time
}

// validatePeriodicityInput validates recurring input and normalizes it into a single internal form.
func validatePeriodicityInput(input PeriodicityInput) (validatedPeriodicityInput, error) {
	if !input.Type.Valid() {
		return validatedPeriodicityInput{}, fmt.Errorf("%w: invalid periodicity type", ErrInvalidInput)
	}

	config := taskdomain.PeriodicityConfig{}

	switch input.Type {
	case taskdomain.PeriodicityTypeDaily:
		interval := 1
		if input.IntervalDays != nil {
			interval = *input.IntervalDays
		}
		if interval < 1 {
			return validatedPeriodicityInput{}, fmt.Errorf("%w: interval_days must be at least 1", ErrInvalidInput)
		}
		config.IntervalDays = &interval

	case taskdomain.PeriodicityTypeMonthly:
		day := 1
		if input.DayOfMonth != nil {
			day = *input.DayOfMonth
		}
		if day < 1 || day > 30 {
			return validatedPeriodicityInput{}, fmt.Errorf("%w: day_of_month must be between 1 and 30", ErrInvalidInput)
		}
		config.DayOfMonth = &day

	case taskdomain.PeriodicityTypeSpecificDates:
		normalizedDates, err := normalizeSpecificDates(input.SpecificDates)
		if err != nil {
			return validatedPeriodicityInput{}, err
		}
		if len(normalizedDates) == 0 {
			return validatedPeriodicityInput{}, fmt.Errorf("%w: specific_dates is required", ErrInvalidInput)
		}
		config.SpecificDates = normalizedDates

	case taskdomain.PeriodicityTypeEvenDays, taskdomain.PeriodicityTypeOddDays:
	default:
		return validatedPeriodicityInput{}, fmt.Errorf("%w: unknown periodicity type", ErrInvalidInput)
	}

	var startAt *time.Time
	if strings.TrimSpace(input.StartDate) != "" {
		parsed, err := parseRecurrenceDate(input.StartDate)
		if err != nil {
			return validatedPeriodicityInput{}, fmt.Errorf("%w: invalid start_date format", ErrInvalidInput)
		}
		startAt = &parsed
	}

	return validatedPeriodicityInput{
		Type:    input.Type,
		Config:  config,
		StartAt: startAt,
	}, nil
}

// calculateInitialNextRun returns the first activation time for a newly created recurring task.
func calculateInitialNextRun(now time.Time, input validatedPeriodicityInput) (*time.Time, error) {
	if input.StartAt != nil {
		startAt := input.StartAt.UTC()
		return &startAt, nil
	}

	base := now.UTC()

	switch input.Type {
	case taskdomain.PeriodicityTypeDaily:
		return &base, nil
	case taskdomain.PeriodicityTypeMonthly:
		day := dereferenceInt(input.Config.DayOfMonth, 1)
		next := nextMonthlyOccurrence(base, day, true)
		return &next, nil
	case taskdomain.PeriodicityTypeEvenDays:
		next := nextEvenOddOccurrence(base, true, true)
		return &next, nil
	case taskdomain.PeriodicityTypeOddDays:
		next := nextEvenOddOccurrence(base, false, true)
		return &next, nil
	case taskdomain.PeriodicityTypeSpecificDates:
		next, err := nextSpecificDateOccurrence(base, input.Config.SpecificDates, true)
		if err != nil {
			return nil, err
		}
		if next == nil {
			return nil, fmt.Errorf("%w: specific_dates must contain today or a future date", ErrInvalidInput)
		}
		return next, nil
	default:
		return nil, fmt.Errorf("%w: unknown periodicity type", ErrInvalidInput)
	}
}

// calculateNextRunFromCompletion returns the next activation time after the task is completed.
func calculateNextRunFromCompletion(completedAt time.Time, periodicity *taskdomain.PeriodicitySettings) (*time.Time, error) {
	if periodicity == nil {
		return nil, nil
	}

	base := completedAt.UTC()

	switch periodicity.Type {
	case taskdomain.PeriodicityTypeDaily:
		interval := dereferenceInt(periodicity.Config.IntervalDays, 1)
		next := base.AddDate(0, 0, interval)
		return &next, nil
	case taskdomain.PeriodicityTypeMonthly:
		day := dereferenceInt(periodicity.Config.DayOfMonth, 1)
		next := nextMonthlyOccurrence(base, day, false)
		return &next, nil
	case taskdomain.PeriodicityTypeEvenDays:
		next := nextEvenOddOccurrence(base, true, false)
		return &next, nil
	case taskdomain.PeriodicityTypeOddDays:
		next := nextEvenOddOccurrence(base, false, false)
		return &next, nil
	case taskdomain.PeriodicityTypeSpecificDates:
		return nextSpecificDateOccurrence(base, periodicity.Config.SpecificDates, false)
	default:
		return nil, fmt.Errorf("%w: unknown periodicity type", ErrInvalidInput)
	}
}

// normalizeSpecificDates trims, validates, deduplicates, and sorts specific recurrence dates.
func normalizeSpecificDates(values []string) ([]string, error) {
	unique := make(map[string]struct{}, len(values))
	normalized := make([]string, 0, len(values))

	for _, raw := range values {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}

		parsed, err := parseRecurrenceDate(trimmed)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid specific_dates value %q", ErrInvalidInput, raw)
		}

		formatted := parsed.Format(recurrenceDateLayout)
		if _, exists := unique[formatted]; exists {
			continue
		}

		unique[formatted] = struct{}{}
		normalized = append(normalized, formatted)
	}

	sort.Strings(normalized)
	return normalized, nil
}

// nextMonthlyOccurrence finds the next monthly run using the requested day of month.
func nextMonthlyOccurrence(base time.Time, day int, allowSameDay bool) time.Time {
	base = base.UTC()

	for offset := 0; offset < 24; offset++ {
		candidateMonth := time.Date(base.Year(), base.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, offset, 0)
		lastDay := daysInMonth(candidateMonth.Year(), candidateMonth.Month())
		if day > lastDay {
			continue
		}

		candidate := time.Date(
			candidateMonth.Year(),
			candidateMonth.Month(),
			day,
			base.Hour(),
			base.Minute(),
			base.Second(),
			base.Nanosecond(),
			time.UTC,
		)

		if candidate.After(base) || (allowSameDay && sameCalendarDate(candidate, base)) {
			return candidate
		}
	}

	return base
}

// nextEvenOddOccurrence finds the next run for even-day or odd-day recurrence rules.
func nextEvenOddOccurrence(base time.Time, even bool, allowSameDay bool) time.Time {
	base = base.UTC()
	candidate := base
	if !allowSameDay {
		candidate = candidate.AddDate(0, 0, 1)
	}

	for {
		if candidate.Day()%2 == 0 && even {
			return candidate
		}
		if candidate.Day()%2 != 0 && !even {
			return candidate
		}
		candidate = candidate.AddDate(0, 0, 1)
	}
}

// nextSpecificDateOccurrence returns the next matching date from the configured fixed date list.
func nextSpecificDateOccurrence(base time.Time, dates []string, allowSameDay bool) (*time.Time, error) {
	base = base.UTC()

	for _, raw := range dates {
		parsed, err := parseRecurrenceDate(raw)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid specific_dates value %q", ErrInvalidInput, raw)
		}

		candidate := time.Date(
			parsed.Year(),
			parsed.Month(),
			parsed.Day(),
			base.Hour(),
			base.Minute(),
			base.Second(),
			base.Nanosecond(),
			time.UTC,
		)

		if candidate.After(base) || (allowSameDay && sameCalendarDate(candidate, base)) {
			return &candidate, nil
		}
	}

	return nil, nil
}

// parseRecurrenceDate parses a recurrence date and normalizes it to a UTC date-only value.
func parseRecurrenceDate(value string) (time.Time, error) {
	parsed, err := time.Parse(recurrenceDateLayout, strings.TrimSpace(value))
	if err != nil {
		return time.Time{}, err
	}

	return time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 0, 0, 0, 0, time.UTC), nil
}

// sameCalendarDate reports whether two timestamps fall on the same UTC calendar date.
func sameCalendarDate(left, right time.Time) bool {
	left = left.UTC()
	right = right.UTC()

	return left.Year() == right.Year() && left.Month() == right.Month() && left.Day() == right.Day()
}

// daysInMonth returns the number of calendar days in the given month.
func daysInMonth(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// dereferenceInt returns the pointed value or a fallback when the pointer is nil.
func dereferenceInt(value *int, fallback int) int {
	if value == nil {
		return fallback
	}

	return *value
}

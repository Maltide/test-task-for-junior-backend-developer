package handlers

import (
	"time"

	taskdomain "example.com/taskservice/internal/domain/task"
	taskusecase "example.com/taskservice/internal/usecase/task"
)

const humanTimeLayout = "2006-01-02 15:04"

type taskMutationDTO struct {
	Title       string               `json:"title"`
	Description string               `json:"description"`
	Status      taskdomain.Status    `json:"status"`
	Periodicity *periodicityInputDTO `json:"periodicity,omitempty"`
}

type periodicityInputDTO struct {
	Type          string   `json:"type"`
	IntervalDays  *int     `json:"interval_days,omitempty"`
	DayOfMonth    *int     `json:"day_of_month,omitempty"`
	SpecificDates []string `json:"specific_dates,omitempty"`
	StartDate     string   `json:"start_date,omitempty"`
}

type taskDTO struct {
	ID          int64             `json:"id"`
	Title       string            `json:"title"`
	Description string            `json:"description"`
	Status      taskdomain.Status `json:"status"`
	CreatedAt   string            `json:"created_at"`
	UpdatedAt   string            `json:"updated_at"`
	TemplateID  *int64            `json:"template_id,omitempty"`
	Recurring   *recurringInfoDTO `json:"recurring,omitempty"`
}

type recurringInfoDTO struct {
	Type      string `json:"type"`
	NextRunAt string `json:"next_run_at,omitempty"`
	IsActive  bool   `json:"is_active"`
}

// newTaskDTO converts a domain task and recurring metadata into an HTTP response payload.
func newTaskDTO(task *taskdomain.Task, recurring *taskusecase.RecurringInfo) taskDTO {
	dto := taskDTO{
		ID:          task.ID,
		Title:       task.Title,
		Description: task.Description,
		Status:      task.Status,
		CreatedAt:   formatHumanTime(task.CreatedAt),
		UpdatedAt:   formatHumanTime(task.UpdatedAt),
		TemplateID:  task.TemplateID,
	}

	if recurring != nil {
		dto.Recurring = &recurringInfoDTO{
			Type:      string(recurring.Type),
			NextRunAt: recurring.NextRunAt,
			IsActive:  recurring.IsActive,
		}
	}

	return dto
}

// formatHumanTime renders timestamps in a compact human-readable UTC format.
func formatHumanTime(value time.Time) string {
	return value.UTC().Format(humanTimeLayout)
}

// toUsecaseInput maps the recurring request payload into the usecase input model.
func (d *periodicityInputDTO) toUsecaseInput() *taskusecase.PeriodicityInput {
	if d == nil {
		return nil
	}

	input := &taskusecase.PeriodicityInput{
		Type:          taskdomain.PeriodicityType(d.Type),
		IntervalDays:  d.IntervalDays,
		DayOfMonth:    d.DayOfMonth,
		SpecificDates: d.SpecificDates,
		StartDate:     d.StartDate,
	}

	return input
}

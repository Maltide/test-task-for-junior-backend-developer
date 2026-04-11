package task

import (
	"context"
	"time"

	taskdomain "example.com/taskservice/internal/domain/task"
)

type Repository interface {
	Create(ctx context.Context, task *taskdomain.Task) (*taskdomain.Task, error)
	GetByID(ctx context.Context, id int64) (*taskdomain.Task, error)
	GetByTemplateID(ctx context.Context, templateID int64) (*taskdomain.Task, error)
	Update(ctx context.Context, task *taskdomain.Task) (*taskdomain.Task, error)
	Delete(ctx context.Context, id int64) error
	List(ctx context.Context) ([]taskdomain.Task, error)
}

type PeriodicitySettingsRepository interface {
	Create(ctx context.Context, settings *taskdomain.PeriodicitySettings) (*taskdomain.PeriodicitySettings, error)
	GetByID(ctx context.Context, id int64) (*taskdomain.PeriodicitySettings, error)
	Delete(ctx context.Context, id int64) error
}

type TemplateRepository interface {
	Create(ctx context.Context, template *taskdomain.TaskTemplate) (*taskdomain.TaskTemplate, error)
	GetByID(ctx context.Context, id int64) (*taskdomain.TaskTemplate, error)
	GetDueTemplates(ctx context.Context, dueBefore time.Time) ([]taskdomain.TaskTemplate, error)
	Update(ctx context.Context, template *taskdomain.TaskTemplate) (*taskdomain.TaskTemplate, error)
	SetActive(ctx context.Context, id int64, isActive bool) error
	Delete(ctx context.Context, id int64) error
}

type Usecase interface {
	Create(ctx context.Context, input CreateInput) (*taskdomain.Task, error)
	GetByID(ctx context.Context, id int64) (*taskdomain.Task, error)
	Update(ctx context.Context, id int64, input UpdateInput) (*taskdomain.Task, error)
	Delete(ctx context.Context, id int64) error
	List(ctx context.Context) ([]taskdomain.Task, error)
	DisableRecurring(ctx context.Context, taskID int64) error
	GetTemplate(ctx context.Context, templateID int64) (*taskdomain.TaskTemplate, error)
}

type CreateInput struct {
	Title       string
	Description string
	Status      taskdomain.Status
	Periodicity *PeriodicityInput
}

type UpdateInput struct {
	Title       string
	Description string
	Status      taskdomain.Status
}

type PeriodicityInput struct {
	Type          taskdomain.PeriodicityType
	IntervalDays  *int
	DayOfMonth    *int
	SpecificDates []string
	StartDate     string
}

type RecurringInfo struct {
	Type      taskdomain.PeriodicityType `json:"type"`
	NextRunAt string                     `json:"next_run_at"`
	IsActive  bool                       `json:"is_active"`
}

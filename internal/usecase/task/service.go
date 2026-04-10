package task

import (
	"context"
	"fmt"
	"strings"
	"time"

	taskdomain "example.com/taskservice/internal/domain/task"
)

type Service struct {
	repo            Repository
	periodicityRepo PeriodicitySettingsRepository
	templateRepo    TemplateRepository
	now             func() time.Time
}

func NewService(
	repo Repository,
	periodicityRepo PeriodicitySettingsRepository,
	templateRepo TemplateRepository,
) *Service {
	return &Service{
		repo:            repo,
		periodicityRepo: periodicityRepo,
		templateRepo:    templateRepo,
		now:             func() time.Time { return time.Now().UTC() },
	}
}

func (s *Service) Create(ctx context.Context, input CreateInput) (*taskdomain.Task, error) {
	normalized, err := validateCreateInput(input)
	if err != nil {
		return nil, err
	}

	now := s.now()
	var templateID *int64
	var periodicityID *int64

	if normalized.Periodicity != nil {
		periodicityInput, err := validatePeriodicityInput(*normalized.Periodicity)
		if err != nil {
			return nil, err
		}

		periodicitySettings, err := s.periodicityRepo.Create(ctx, &taskdomain.PeriodicitySettings{
			Type:      periodicityInput.Type,
			Config:    periodicityInput.Config,
			CreatedAt: now,
		})
		if err != nil {
			return nil, err
		}
		periodicityID = &periodicitySettings.ID

		initialNextRun, err := calculateInitialNextRun(now, periodicityInput)
		if err != nil {
			_ = s.periodicityRepo.Delete(ctx, periodicitySettings.ID)
			return nil, err
		}

		template := &taskdomain.TaskTemplate{
			Title:         normalized.Title,
			Description:   normalized.Description,
			Status:        normalized.Status,
			PeriodicityID: &periodicitySettings.ID,
			NextRunAt:     initialNextRun,
			IsActive:      true,
			CreatedAt:     now,
			UpdatedAt:     now,
		}

		createdTemplate, err := s.templateRepo.Create(ctx, template)
		if err != nil {
			_ = s.periodicityRepo.Delete(ctx, periodicitySettings.ID)
			return nil, err
		}

		templateID = &createdTemplate.ID
	}

	model := &taskdomain.Task{
		Title:       normalized.Title,
		Description: normalized.Description,
		Status:      normalized.Status,
		TemplateID:  templateID,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	created, err := s.repo.Create(ctx, model)
	if err != nil {
		if templateID != nil {
			_ = s.templateRepo.Delete(ctx, *templateID)
		}
		if periodicityID != nil {
			_ = s.periodicityRepo.Delete(ctx, *periodicityID)
		}
		return nil, err
	}

	return created, nil
}

func (s *Service) GetByID(ctx context.Context, id int64) (*taskdomain.Task, error) {
	if id <= 0 {
		return nil, fmt.Errorf("%w: id must be positive", ErrInvalidInput)
	}

	return s.repo.GetByID(ctx, id)
}

func (s *Service) Update(ctx context.Context, id int64, input UpdateInput) (*taskdomain.Task, error) {
	if id <= 0 {
		return nil, fmt.Errorf("%w: id must be positive", ErrInvalidInput)
	}

	existing, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	normalized, err := validateUpdateInput(input)
	if err != nil {
		return nil, err
	}

	model := &taskdomain.Task{
		ID:          id,
		Title:       normalized.Title,
		Description: normalized.Description,
		Status:      normalized.Status,
		TemplateID:  existing.TemplateID,
		UpdatedAt:   s.now(),
	}

	updated, err := s.repo.Update(ctx, model)
	if err != nil {
		return nil, err
	}

	if existing.TemplateID == nil {
		return updated, nil
	}

	template, err := s.templateRepo.GetByID(ctx, *existing.TemplateID)
	if err != nil {
		return nil, err
	}

	template.Title = updated.Title
	template.Description = updated.Description
	template.Status = updated.Status
	template.UpdatedAt = updated.UpdatedAt

	if template.IsActive && existing.Status != taskdomain.StatusDone && updated.Status == taskdomain.StatusDone {
		if template.PeriodicityID == nil {
			return nil, fmt.Errorf("%w: recurring task has no periodicity settings", ErrInvalidInput)
		}

		periodicity, err := s.periodicityRepo.GetByID(ctx, *template.PeriodicityID)
		if err != nil {
			return nil, err
		}

		nextRunAt, err := calculateNextRunFromCompletion(updated.UpdatedAt, periodicity)
		if err != nil {
			return nil, err
		}

		if nextRunAt == nil {
			template.IsActive = false
			template.NextRunAt = nil
		} else {
			template.NextRunAt = nextRunAt
		}
	}

	if _, err := s.templateRepo.Update(ctx, template); err != nil {
		return nil, err
	}

	return updated, nil
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	if id <= 0 {
		return fmt.Errorf("%w: id must be positive", ErrInvalidInput)
	}

	task, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return err
	}

	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}

	if task.TemplateID == nil {
		return nil
	}

	template, err := s.templateRepo.GetByID(ctx, *task.TemplateID)
	if err != nil {
		return err
	}

	if err := s.templateRepo.Delete(ctx, *task.TemplateID); err != nil {
		return err
	}

	if template.PeriodicityID != nil {
		if err := s.periodicityRepo.Delete(ctx, *template.PeriodicityID); err != nil {
			return err
		}
	}

	return nil
}

func (s *Service) List(ctx context.Context) ([]taskdomain.Task, error) {
	return s.repo.List(ctx)
}

// DisableRecurring marks the recurring template linked to the task as inactive.
func (s *Service) DisableRecurring(ctx context.Context, taskID int64) error {
	if taskID <= 0 {
		return fmt.Errorf("%w: id must be positive", ErrInvalidInput)
	}

	task, err := s.repo.GetByID(ctx, taskID)
	if err != nil {
		return err
	}

	if task.TemplateID == nil {
		return fmt.Errorf("%w: task is not recurring", ErrInvalidInput)
	}

	return s.templateRepo.SetActive(ctx, *task.TemplateID, false)
}

// GetTemplate loads a recurring template and enriches it with periodicity settings when available.
func (s *Service) GetTemplate(ctx context.Context, templateID int64) (*taskdomain.TaskTemplate, error) {
	if templateID <= 0 {
		return nil, fmt.Errorf("%w: template id must be positive", ErrInvalidInput)
	}

	template, err := s.templateRepo.GetByID(ctx, templateID)
	if err != nil {
		return nil, err
	}

	if template.PeriodicityID != nil {
		periodicity, err := s.periodicityRepo.GetByID(ctx, *template.PeriodicityID)
		if err == nil {
			template.Periodicity = periodicity
		}
	}

	return template, nil
}

func validateCreateInput(input CreateInput) (CreateInput, error) {
	input.Title = strings.TrimSpace(input.Title)
	input.Description = strings.TrimSpace(input.Description)

	if input.Title == "" {
		return CreateInput{}, fmt.Errorf("%w: title is required", ErrInvalidInput)
	}

	if input.Status == "" {
		input.Status = taskdomain.StatusNew
	}

	if !input.Status.Valid() {
		return CreateInput{}, fmt.Errorf("%w: invalid status", ErrInvalidInput)
	}

	return input, nil
}

func validateUpdateInput(input UpdateInput) (UpdateInput, error) {
	input.Title = strings.TrimSpace(input.Title)
	input.Description = strings.TrimSpace(input.Description)

	if input.Title == "" {
		return UpdateInput{}, fmt.Errorf("%w: title is required", ErrInvalidInput)
	}

	if !input.Status.Valid() {
		return UpdateInput{}, fmt.Errorf("%w: invalid status", ErrInvalidInput)
	}

	return input, nil
}

package task

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	taskdomain "example.com/taskservice/internal/domain/task"
)

// TestCreateRecurringTaskNormalizesSpecificDates verifies that fixed dates are sorted and deduplicated on create.
func TestCreateRecurringTaskNormalizesSpecificDates(t *testing.T) {
	fixedNow := time.Date(2026, 4, 10, 9, 30, 0, 0, time.UTC)

	taskRepo := &fakeTaskRepository{
		createFunc: func(_ context.Context, task *taskdomain.Task) (*taskdomain.Task, error) {
			created := cloneTask(task)
			created.ID = 1
			return created, nil
		},
	}
	periodicityRepo := &fakePeriodicityRepository{
		createFunc: func(_ context.Context, settings *taskdomain.PeriodicitySettings) (*taskdomain.PeriodicitySettings, error) {
			created := clonePeriodicity(settings)
			created.ID = 20
			return created, nil
		},
	}
	templateRepo := &fakeTemplateRepository{
		createFunc: func(_ context.Context, template *taskdomain.TaskTemplate) (*taskdomain.TaskTemplate, error) {
			created := cloneTemplate(template)
			created.ID = 10
			return created, nil
		},
	}

	service := NewService(taskRepo, periodicityRepo, templateRepo)
	service.now = func() time.Time { return fixedNow }

	created, err := service.Create(context.Background(), CreateInput{
		Title:       "Quarter report",
		Description: "Prepare quarter report",
		Status:      taskdomain.StatusNew,
		Periodicity: &PeriodicityInput{
			Type:          taskdomain.PeriodicityTypeSpecificDates,
			SpecificDates: []string{"2026-04-12", "2026-04-11", "2026-04-12"},
		},
	})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}

	if created.TemplateID == nil || *created.TemplateID != 10 {
		t.Fatalf("expected created task to keep recurring template link, got %+v", created.TemplateID)
	}

	if periodicityRepo.created == nil {
		t.Fatal("expected periodicity settings to be created")
	}

	expectedDates := []string{"2026-04-11", "2026-04-12"}
	if !reflect.DeepEqual(periodicityRepo.created.Config.SpecificDates, expectedDates) {
		t.Fatalf("expected normalized dates %v, got %v", expectedDates, periodicityRepo.created.Config.SpecificDates)
	}

	if templateRepo.created == nil || templateRepo.created.NextRunAt == nil {
		t.Fatal("expected recurring settings to store next run time")
	}

	expectedNextRun := time.Date(2026, 4, 11, 9, 30, 0, 0, time.UTC)
	if !templateRepo.created.NextRunAt.Equal(expectedNextRun) {
		t.Fatalf("expected next run %s, got %s", expectedNextRun, templateRepo.created.NextRunAt.UTC())
	}
}

// TestUpdateRecurringTaskDoneSchedulesNextRun verifies that completing a recurring task schedules its next activation.
func TestUpdateRecurringTaskDoneSchedulesNextRun(t *testing.T) {
	fixedNow := time.Date(2026, 4, 10, 14, 30, 0, 0, time.UTC)
	templateID := int64(10)
	periodicityID := int64(20)

	existingTask := &taskdomain.Task{
		ID:          1,
		Title:       "Daily patient calls",
		Description: "Call discharged patients",
		Status:      taskdomain.StatusInProgress,
		CreatedAt:   fixedNow.Add(-2 * time.Hour),
		UpdatedAt:   fixedNow.Add(-time.Hour),
		TemplateID:  &templateID,
	}

	periodicity := &taskdomain.PeriodicitySettings{
		ID:   periodicityID,
		Type: taskdomain.PeriodicityTypeDaily,
		Config: taskdomain.PeriodicityConfig{
			IntervalDays: intPtr(1),
		},
	}

	taskRepo := &fakeTaskRepository{
		getByIDFunc: func(_ context.Context, id int64) (*taskdomain.Task, error) {
			if id != existingTask.ID {
				t.Fatalf("unexpected task id: %d", id)
			}
			return cloneTask(existingTask), nil
		},
		updateFunc: func(_ context.Context, task *taskdomain.Task) (*taskdomain.Task, error) {
			updated := cloneTask(task)
			updated.CreatedAt = existingTask.CreatedAt
			return updated, nil
		},
	}
	templateRepo := &fakeTemplateRepository{
		getByIDFunc: func(_ context.Context, id int64) (*taskdomain.TaskTemplate, error) {
			if id != templateID {
				t.Fatalf("unexpected template id: %d", id)
			}
			return &taskdomain.TaskTemplate{
				ID:            templateID,
				Title:         existingTask.Title,
				Description:   existingTask.Description,
				Status:        existingTask.Status,
				PeriodicityID: &periodicityID,
				NextRunAt:     timePtr(fixedNow.Add(-30 * time.Minute)),
				IsActive:      true,
				CreatedAt:     fixedNow.Add(-24 * time.Hour),
				UpdatedAt:     fixedNow.Add(-time.Hour),
			}, nil
		},
		updateFunc: func(_ context.Context, template *taskdomain.TaskTemplate) (*taskdomain.TaskTemplate, error) {
			return cloneTemplate(template), nil
		},
	}
	periodicityRepo := &fakePeriodicityRepository{
		getByIDFunc: func(_ context.Context, id int64) (*taskdomain.PeriodicitySettings, error) {
			if id != periodicityID {
				t.Fatalf("unexpected periodicity id: %d", id)
			}
			return clonePeriodicity(periodicity), nil
		},
	}

	service := NewService(taskRepo, periodicityRepo, templateRepo)
	service.now = func() time.Time { return fixedNow }

	updated, err := service.Update(context.Background(), existingTask.ID, UpdateInput{
		Title:       existingTask.Title,
		Description: existingTask.Description,
		Status:      taskdomain.StatusDone,
	})
	if err != nil {
		t.Fatalf("Update returned error: %v", err)
	}

	if updated.TemplateID == nil || *updated.TemplateID != templateID {
		t.Fatalf("expected update to preserve recurring link, got %+v", updated.TemplateID)
	}

	if len(taskRepo.updated) != 1 {
		t.Fatalf("expected exactly one task update, got %d", len(taskRepo.updated))
	}

	if taskRepo.updated[0].Status != taskdomain.StatusDone {
		t.Fatalf("expected task status done, got %s", taskRepo.updated[0].Status)
	}

	if len(templateRepo.updated) != 1 || templateRepo.updated[0].NextRunAt == nil {
		t.Fatal("expected recurring settings to be updated with a next run")
	}

	expectedNextRun := fixedNow.AddDate(0, 0, 1)
	if !templateRepo.updated[0].NextRunAt.Equal(expectedNextRun) {
		t.Fatalf("expected next run %s, got %s", expectedNextRun, templateRepo.updated[0].NextRunAt.UTC())
	}
}

// TestSchedulerReactivatesDueCompletedTask verifies that the scheduler reopens due recurring tasks in place.
func TestSchedulerReactivatesDueCompletedTask(t *testing.T) {
	fixedNow := time.Date(2026, 4, 10, 14, 30, 0, 0, time.UTC)
	templateID := int64(10)

	taskRepo := &fakeTaskRepository{
		getByTemplateIDFunc: func(_ context.Context, id int64) (*taskdomain.Task, error) {
			if id != templateID {
				t.Fatalf("unexpected template id: %d", id)
			}

			return &taskdomain.Task{
				ID:          1,
				Title:       "Daily patient calls",
				Description: "Call discharged patients",
				Status:      taskdomain.StatusDone,
				CreatedAt:   fixedNow.Add(-48 * time.Hour),
				UpdatedAt:   fixedNow.Add(-2 * time.Hour),
				TemplateID:  &templateID,
			}, nil
		},
		updateFunc: func(_ context.Context, task *taskdomain.Task) (*taskdomain.Task, error) {
			return cloneTask(task), nil
		},
	}
	templateRepo := &fakeTemplateRepository{
		dueTemplatesFunc: func(_ context.Context, dueBefore time.Time) ([]taskdomain.TaskTemplate, error) {
			if !dueBefore.Equal(fixedNow) {
				t.Fatalf("unexpected dueBefore: %v", dueBefore)
			}

			return []taskdomain.TaskTemplate{{
				ID:          templateID,
				Title:       "Daily patient calls",
				Description: "Call discharged patients",
				Status:      taskdomain.StatusDone,
				NextRunAt:   timePtr(fixedNow.Add(-time.Minute)),
				IsActive:    true,
			}}, nil
		},
		updateFunc: func(_ context.Context, template *taskdomain.TaskTemplate) (*taskdomain.TaskTemplate, error) {
			return cloneTemplate(template), nil
		},
	}

	scheduler := NewScheduler(templateRepo, taskRepo, time.Minute)
	scheduler.now = func() time.Time { return fixedNow }

	scheduler.processTasks(context.Background())

	if len(taskRepo.updated) != 1 {
		t.Fatalf("expected scheduler to update one task, got %d", len(taskRepo.updated))
	}

	if taskRepo.updated[0].Status != taskdomain.StatusNew {
		t.Fatalf("expected scheduler to reactivate task, got %s", taskRepo.updated[0].Status)
	}

	if len(templateRepo.updated) != 1 {
		t.Fatalf("expected scheduler to sync recurring settings once, got %d", len(templateRepo.updated))
	}

	if templateRepo.updated[0].NextRunAt != nil {
		t.Fatalf("expected scheduler to clear next run after reactivation, got %v", templateRepo.updated[0].NextRunAt)
	}
}

// TestValidatePeriodicityInput verifies recurring input normalization and validation rules.
func TestValidatePeriodicityInput(t *testing.T) {
	tests := []struct {
		name        string
		input       PeriodicityInput
		wantType    taskdomain.PeriodicityType
		wantDates   []string
		wantErr     string
		wantStartAt *time.Time
	}{
		{
			name: "normalizes specific dates and start date",
			input: PeriodicityInput{
				Type:          taskdomain.PeriodicityTypeSpecificDates,
				SpecificDates: []string{"2026-04-12", "2026-04-11", "2026-04-12"},
				StartDate:     "2026-04-10",
			},
			wantType:    taskdomain.PeriodicityTypeSpecificDates,
			wantDates:   []string{"2026-04-11", "2026-04-12"},
			wantStartAt: timePtr(time.Date(2026, 4, 10, 0, 0, 0, 0, time.UTC)),
		},
		{
			name: "rejects invalid daily interval",
			input: PeriodicityInput{
				Type:         taskdomain.PeriodicityTypeDaily,
				IntervalDays: intPtr(0),
			},
			wantErr: "interval_days must be at least 1",
		},
		{
			name: "rejects invalid start date",
			input: PeriodicityInput{
				Type:      taskdomain.PeriodicityTypeDaily,
				StartDate: "10-04-2026",
			},
			wantErr: "invalid start_date format",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			result, err := validatePeriodicityInput(testCase.input)
			if testCase.wantErr != "" {
				if err == nil {
					t.Fatalf("expected error %q, got nil", testCase.wantErr)
				}
				if !strings.Contains(err.Error(), testCase.wantErr) {
					t.Fatalf("expected error containing %q, got %q", testCase.wantErr, err.Error())
				}
				return
			}

			if err != nil {
				t.Fatalf("validatePeriodicityInput returned error: %v", err)
			}

			if result.Type != testCase.wantType {
				t.Fatalf("expected type %s, got %s", testCase.wantType, result.Type)
			}

			if !reflect.DeepEqual(result.Config.SpecificDates, testCase.wantDates) {
				t.Fatalf("expected dates %v, got %v", testCase.wantDates, result.Config.SpecificDates)
			}

			if !equalOptionalTime(result.StartAt, testCase.wantStartAt) {
				t.Fatalf("expected start time %v, got %v", testCase.wantStartAt, result.StartAt)
			}
		})
	}
}

// TestCalculateInitialNextRun verifies the first scheduled time for each supported recurrence type.
func TestCalculateInitialNextRun(t *testing.T) {
	base := time.Date(2026, 4, 10, 13, 56, 39, 0, time.UTC)

	tests := []struct {
		name      string
		input     validatedPeriodicityInput
		want      *time.Time
		wantError string
	}{
		{
			name: "daily starts immediately",
			input: validatedPeriodicityInput{
				Type: taskdomain.PeriodicityTypeDaily,
			},
			want: timePtr(base),
		},
		{
			name: "monthly uses same day when available",
			input: validatedPeriodicityInput{
				Type: taskdomain.PeriodicityTypeMonthly,
				Config: taskdomain.PeriodicityConfig{
					DayOfMonth: intPtr(10),
				},
			},
			want: timePtr(base),
		},
		{
			name: "specific dates returns first future date",
			input: validatedPeriodicityInput{
				Type: taskdomain.PeriodicityTypeSpecificDates,
				Config: taskdomain.PeriodicityConfig{
					SpecificDates: []string{"2026-04-11", "2026-04-15"},
				},
			},
			want: timePtr(time.Date(2026, 4, 11, 13, 56, 39, 0, time.UTC)),
		},
		{
			name: "specific dates requires current or future date",
			input: validatedPeriodicityInput{
				Type: taskdomain.PeriodicityTypeSpecificDates,
				Config: taskdomain.PeriodicityConfig{
					SpecificDates: []string{"2026-04-09"},
				},
			},
			wantError: "specific_dates must contain today or a future date",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			result, err := calculateInitialNextRun(base, testCase.input)
			if testCase.wantError != "" {
				if err == nil {
					t.Fatalf("expected error %q, got nil", testCase.wantError)
				}
				if !strings.Contains(err.Error(), testCase.wantError) {
					t.Fatalf("expected error containing %q, got %q", testCase.wantError, err.Error())
				}
				return
			}

			if err != nil {
				t.Fatalf("calculateInitialNextRun returned error: %v", err)
			}

			if !equalOptionalTime(result, testCase.want) {
				t.Fatalf("expected next run %v, got %v", testCase.want, result)
			}
		})
	}
}

// TestCalculateNextRunFromCompletion verifies how the next run is derived after completion.
func TestCalculateNextRunFromCompletion(t *testing.T) {
	completedAt := time.Date(2026, 4, 10, 14, 30, 0, 0, time.UTC)

	tests := []struct {
		name      string
		settings  *taskdomain.PeriodicitySettings
		want      *time.Time
		wantError string
	}{
		{
			name: "daily shifts by interval",
			settings: &taskdomain.PeriodicitySettings{
				Type: taskdomain.PeriodicityTypeDaily,
				Config: taskdomain.PeriodicityConfig{
					IntervalDays: intPtr(2),
				},
			},
			want: timePtr(time.Date(2026, 4, 12, 14, 30, 0, 0, time.UTC)),
		},
		{
			name: "monthly skips missing target in current month",
			settings: &taskdomain.PeriodicitySettings{
				Type: taskdomain.PeriodicityTypeMonthly,
				Config: taskdomain.PeriodicityConfig{
					DayOfMonth: intPtr(30),
				},
			},
			want: timePtr(time.Date(2026, 4, 30, 14, 30, 0, 0, time.UTC)),
		},
		{
			name: "specific dates returns nil when exhausted",
			settings: &taskdomain.PeriodicitySettings{
				Type: taskdomain.PeriodicityTypeSpecificDates,
				Config: taskdomain.PeriodicityConfig{
					SpecificDates: []string{"2026-04-09", "2026-04-10"},
				},
			},
			want: nil,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			result, err := calculateNextRunFromCompletion(completedAt, testCase.settings)
			if testCase.wantError != "" {
				if err == nil {
					t.Fatalf("expected error %q, got nil", testCase.wantError)
				}
				if !strings.Contains(err.Error(), testCase.wantError) {
					t.Fatalf("expected error containing %q, got %q", testCase.wantError, err.Error())
				}
				return
			}

			if err != nil {
				t.Fatalf("calculateNextRunFromCompletion returned error: %v", err)
			}

			if !equalOptionalTime(result, testCase.want) {
				t.Fatalf("expected next run %v, got %v", testCase.want, result)
			}
		})
	}
}

// TestUpdateRecurringTaskSpecificDatesDeactivatesWhenDatesExhausted verifies that exhausted fixed dates disable recurrence.
func TestUpdateRecurringTaskSpecificDatesDeactivatesWhenDatesExhausted(t *testing.T) {
	fixedNow := time.Date(2026, 4, 10, 14, 30, 0, 0, time.UTC)
	templateID := int64(10)
	periodicityID := int64(20)

	existingTask := &taskdomain.Task{
		ID:          1,
		Title:       "Specific dates task",
		Description: "Only for fixed dates",
		Status:      taskdomain.StatusInProgress,
		CreatedAt:   fixedNow.Add(-2 * time.Hour),
		UpdatedAt:   fixedNow.Add(-time.Hour),
		TemplateID:  &templateID,
	}

	taskRepo := &fakeTaskRepository{
		getByIDFunc: func(_ context.Context, id int64) (*taskdomain.Task, error) {
			return cloneTask(existingTask), nil
		},
		updateFunc: func(_ context.Context, task *taskdomain.Task) (*taskdomain.Task, error) {
			updated := cloneTask(task)
			updated.CreatedAt = existingTask.CreatedAt
			return updated, nil
		},
	}
	templateRepo := &fakeTemplateRepository{
		getByIDFunc: func(_ context.Context, id int64) (*taskdomain.TaskTemplate, error) {
			return &taskdomain.TaskTemplate{
				ID:            templateID,
				Title:         existingTask.Title,
				Description:   existingTask.Description,
				Status:        existingTask.Status,
				PeriodicityID: &periodicityID,
				NextRunAt:     timePtr(fixedNow.Add(-30 * time.Minute)),
				IsActive:      true,
			}, nil
		},
		updateFunc: func(_ context.Context, template *taskdomain.TaskTemplate) (*taskdomain.TaskTemplate, error) {
			return cloneTemplate(template), nil
		},
	}
	periodicityRepo := &fakePeriodicityRepository{
		getByIDFunc: func(_ context.Context, id int64) (*taskdomain.PeriodicitySettings, error) {
			return &taskdomain.PeriodicitySettings{
				ID:   periodicityID,
				Type: taskdomain.PeriodicityTypeSpecificDates,
				Config: taskdomain.PeriodicityConfig{
					SpecificDates: []string{"2026-04-09", "2026-04-10"},
				},
			}, nil
		},
	}

	service := NewService(taskRepo, periodicityRepo, templateRepo)
	service.now = func() time.Time { return fixedNow }

	_, err := service.Update(context.Background(), existingTask.ID, UpdateInput{
		Title:       existingTask.Title,
		Description: existingTask.Description,
		Status:      taskdomain.StatusDone,
	})
	if err != nil {
		t.Fatalf("Update returned error: %v", err)
	}

	if len(templateRepo.updated) != 1 {
		t.Fatalf("expected template to be updated once, got %d", len(templateRepo.updated))
	}

	if templateRepo.updated[0].IsActive {
		t.Fatal("expected recurring settings to be deactivated when specific dates are exhausted")
	}

	if templateRepo.updated[0].NextRunAt != nil {
		t.Fatalf("expected next run to be cleared, got %v", templateRepo.updated[0].NextRunAt)
	}
}

// TestDisableRecurring verifies that disabling recurrence marks the template as inactive.
func TestDisableRecurring(t *testing.T) {
	templateID := int64(10)
	taskRepo := &fakeTaskRepository{
		getByIDFunc: func(_ context.Context, id int64) (*taskdomain.Task, error) {
			return &taskdomain.Task{ID: id, TemplateID: &templateID}, nil
		},
	}
	templateRepo := &fakeTemplateRepository{}
	service := NewService(taskRepo, &fakePeriodicityRepository{}, templateRepo)

	if err := service.DisableRecurring(context.Background(), 1); err != nil {
		t.Fatalf("DisableRecurring returned error: %v", err)
	}

	if len(templateRepo.setActiveCalls) != 1 {
		t.Fatalf("expected SetActive to be called once, got %d", len(templateRepo.setActiveCalls))
	}

	call := templateRepo.setActiveCalls[0]
	if call.id != templateID || call.isActive {
		t.Fatalf("unexpected SetActive call: %+v", call)
	}
}

// TestDeleteRecurringTaskCleansTemplateAndPeriodicity verifies that deleting a recurring task removes linked recurring data.
func TestDeleteRecurringTaskCleansTemplateAndPeriodicity(t *testing.T) {
	templateID := int64(10)
	periodicityID := int64(20)
	taskRepo := &fakeTaskRepository{
		getByIDFunc: func(_ context.Context, id int64) (*taskdomain.Task, error) {
			return &taskdomain.Task{ID: id, TemplateID: &templateID}, nil
		},
	}
	templateRepo := &fakeTemplateRepository{
		getByIDFunc: func(_ context.Context, id int64) (*taskdomain.TaskTemplate, error) {
			return &taskdomain.TaskTemplate{ID: templateID, PeriodicityID: &periodicityID}, nil
		},
	}
	periodicityRepo := &fakePeriodicityRepository{}
	service := NewService(taskRepo, periodicityRepo, templateRepo)

	if err := service.Delete(context.Background(), 1); err != nil {
		t.Fatalf("Delete returned error: %v", err)
	}

	if len(taskRepo.deletedIDs) != 1 || taskRepo.deletedIDs[0] != 1 {
		t.Fatalf("expected task delete to be called once for id 1, got %v", taskRepo.deletedIDs)
	}

	if len(templateRepo.deletedIDs) != 1 || templateRepo.deletedIDs[0] != templateID {
		t.Fatalf("expected template delete for id %d, got %v", templateID, templateRepo.deletedIDs)
	}

	if len(periodicityRepo.deletedIDs) != 1 || periodicityRepo.deletedIDs[0] != periodicityID {
		t.Fatalf("expected periodicity delete for id %d, got %v", periodicityID, periodicityRepo.deletedIDs)
	}
}

type fakeTaskRepository struct {
	created             *taskdomain.Task
	updated             []*taskdomain.Task
	deletedIDs          []int64
	getByIDFunc         func(ctx context.Context, id int64) (*taskdomain.Task, error)
	getByTemplateIDFunc func(ctx context.Context, templateID int64) (*taskdomain.Task, error)
	createFunc          func(ctx context.Context, task *taskdomain.Task) (*taskdomain.Task, error)
	updateFunc          func(ctx context.Context, task *taskdomain.Task) (*taskdomain.Task, error)
	deleteFunc          func(ctx context.Context, id int64) error
	listFunc            func(ctx context.Context) ([]taskdomain.Task, error)
}

// Create stores the last created task and returns a clone for stable test assertions.
func (f *fakeTaskRepository) Create(ctx context.Context, task *taskdomain.Task) (*taskdomain.Task, error) {
	f.created = cloneTask(task)
	if f.createFunc != nil {
		return f.createFunc(ctx, task)
	}
	return cloneTask(task), nil
}

// GetByID returns the configured task lookup result for the test repository.
func (f *fakeTaskRepository) GetByID(ctx context.Context, id int64) (*taskdomain.Task, error) {
	if f.getByIDFunc != nil {
		return f.getByIDFunc(ctx, id)
	}
	return nil, taskdomain.ErrNotFound
}

// GetByTemplateID returns the configured task lookup result for the test repository.
func (f *fakeTaskRepository) GetByTemplateID(ctx context.Context, templateID int64) (*taskdomain.Task, error) {
	if f.getByTemplateIDFunc != nil {
		return f.getByTemplateIDFunc(ctx, templateID)
	}
	return nil, taskdomain.ErrNotFound
}

// Update records task updates and returns a clone for test assertions.
func (f *fakeTaskRepository) Update(ctx context.Context, task *taskdomain.Task) (*taskdomain.Task, error) {
	f.updated = append(f.updated, cloneTask(task))
	if f.updateFunc != nil {
		return f.updateFunc(ctx, task)
	}
	return cloneTask(task), nil
}

// Delete records deleted task identifiers in the fake repository.
func (f *fakeTaskRepository) Delete(ctx context.Context, id int64) error {
	f.deletedIDs = append(f.deletedIDs, id)
	if f.deleteFunc != nil {
		return f.deleteFunc(ctx, id)
	}
	return nil
}

// List returns the configured task list for scheduler-related tests.
func (f *fakeTaskRepository) List(ctx context.Context) ([]taskdomain.Task, error) {
	if f.listFunc != nil {
		return f.listFunc(ctx)
	}
	return nil, nil
}

type fakeTemplateRepository struct {
	created          *taskdomain.TaskTemplate
	updated          []*taskdomain.TaskTemplate
	deletedIDs       []int64
	setActiveCalls   []setActiveCall
	createFunc       func(ctx context.Context, template *taskdomain.TaskTemplate) (*taskdomain.TaskTemplate, error)
	getByIDFunc      func(ctx context.Context, id int64) (*taskdomain.TaskTemplate, error)
	dueTemplatesFunc func(ctx context.Context, dueBefore time.Time) ([]taskdomain.TaskTemplate, error)
	updateFunc       func(ctx context.Context, template *taskdomain.TaskTemplate) (*taskdomain.TaskTemplate, error)
	setActive        func(ctx context.Context, id int64, isActive bool) error
	deleteFunc       func(ctx context.Context, id int64) error
}

type setActiveCall struct {
	id       int64
	isActive bool
}

// Create stores the last created template and returns a clone for assertions.
func (f *fakeTemplateRepository) Create(ctx context.Context, template *taskdomain.TaskTemplate) (*taskdomain.TaskTemplate, error) {
	f.created = cloneTemplate(template)
	if f.createFunc != nil {
		return f.createFunc(ctx, template)
	}
	return cloneTemplate(template), nil
}

// GetByID returns the configured template lookup result for the fake repository.
func (f *fakeTemplateRepository) GetByID(ctx context.Context, id int64) (*taskdomain.TaskTemplate, error) {
	if f.getByIDFunc != nil {
		return f.getByIDFunc(ctx, id)
	}
	return nil, taskdomain.ErrNotFound
}

// GetDueTemplates returns the configured list of due recurring templates for the fake repository.
func (f *fakeTemplateRepository) GetDueTemplates(ctx context.Context, dueBefore time.Time) ([]taskdomain.TaskTemplate, error) {
	if f.dueTemplatesFunc != nil {
		return f.dueTemplatesFunc(ctx, dueBefore)
	}
	return nil, nil
}

// Update records template updates and returns a clone for assertions.
func (f *fakeTemplateRepository) Update(ctx context.Context, template *taskdomain.TaskTemplate) (*taskdomain.TaskTemplate, error) {
	f.updated = append(f.updated, cloneTemplate(template))
	if f.updateFunc != nil {
		return f.updateFunc(ctx, template)
	}
	return cloneTemplate(template), nil
}

// SetActive records active-state changes for recurring templates in tests.
func (f *fakeTemplateRepository) SetActive(ctx context.Context, id int64, isActive bool) error {
	f.setActiveCalls = append(f.setActiveCalls, setActiveCall{id: id, isActive: isActive})
	if f.setActive != nil {
		return f.setActive(ctx, id, isActive)
	}
	return nil
}

// Delete records deleted template identifiers in the fake repository.
func (f *fakeTemplateRepository) Delete(ctx context.Context, id int64) error {
	f.deletedIDs = append(f.deletedIDs, id)
	if f.deleteFunc != nil {
		return f.deleteFunc(ctx, id)
	}
	return nil
}

type fakePeriodicityRepository struct {
	created     *taskdomain.PeriodicitySettings
	deletedIDs  []int64
	createFunc  func(ctx context.Context, settings *taskdomain.PeriodicitySettings) (*taskdomain.PeriodicitySettings, error)
	getByIDFunc func(ctx context.Context, id int64) (*taskdomain.PeriodicitySettings, error)
	deleteFunc  func(ctx context.Context, id int64) error
}

// Create stores the last created periodicity settings record and returns a clone for assertions.
func (f *fakePeriodicityRepository) Create(ctx context.Context, settings *taskdomain.PeriodicitySettings) (*taskdomain.PeriodicitySettings, error) {
	f.created = clonePeriodicity(settings)
	if f.createFunc != nil {
		return f.createFunc(ctx, settings)
	}
	return clonePeriodicity(settings), nil
}

// GetByID returns the configured periodicity lookup result for the fake repository.
func (f *fakePeriodicityRepository) GetByID(ctx context.Context, id int64) (*taskdomain.PeriodicitySettings, error) {
	if f.getByIDFunc != nil {
		return f.getByIDFunc(ctx, id)
	}
	return nil, taskdomain.ErrNotFound
}

// Delete records deleted periodicity identifiers in the fake repository.
func (f *fakePeriodicityRepository) Delete(ctx context.Context, id int64) error {
	f.deletedIDs = append(f.deletedIDs, id)
	if f.deleteFunc != nil {
		return f.deleteFunc(ctx, id)
	}
	return nil
}

// equalOptionalTime compares two optional timestamps, treating nil as an absent value.
func equalOptionalTime(actual, expected *time.Time) bool {
	if actual == nil || expected == nil {
		return actual == nil && expected == nil
	}

	return actual.Equal(*expected)
}

// cloneTask creates an isolated copy of a task for test assertions.
func cloneTask(task *taskdomain.Task) *taskdomain.Task {
	if task == nil {
		return nil
	}
	clone := *task
	if task.TemplateID != nil {
		clone.TemplateID = int64Ptr(*task.TemplateID)
	}
	return &clone
}

// cloneTemplate creates an isolated copy of a task template for test assertions.
func cloneTemplate(template *taskdomain.TaskTemplate) *taskdomain.TaskTemplate {
	if template == nil {
		return nil
	}
	clone := *template
	if template.PeriodicityID != nil {
		clone.PeriodicityID = int64Ptr(*template.PeriodicityID)
	}
	if template.NextRunAt != nil {
		clone.NextRunAt = timePtr(template.NextRunAt.UTC())
	}
	if template.Periodicity != nil {
		clone.Periodicity = clonePeriodicity(template.Periodicity)
	}
	return &clone
}

// clonePeriodicity creates an isolated copy of periodicity settings for test assertions.
func clonePeriodicity(settings *taskdomain.PeriodicitySettings) *taskdomain.PeriodicitySettings {
	if settings == nil {
		return nil
	}
	clone := *settings
	if settings.Config.IntervalDays != nil {
		clone.Config.IntervalDays = intPtr(*settings.Config.IntervalDays)
	}
	if settings.Config.DayOfMonth != nil {
		clone.Config.DayOfMonth = intPtr(*settings.Config.DayOfMonth)
	}
	clone.Config.SpecificDates = append([]string(nil), settings.Config.SpecificDates...)
	return &clone
}

// intPtr returns an integer pointer for compact test data setup.
func intPtr(value int) *int {
	return &value
}

// int64Ptr returns an int64 pointer for compact test data setup.
func int64Ptr(value int64) *int64 {
	return &value
}

// timePtr returns a time pointer that does not alias the original value.
func timePtr(value time.Time) *time.Time {
	copyValue := value
	return &copyValue
}

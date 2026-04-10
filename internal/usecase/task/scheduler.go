package task

import (
	"context"
	"log"
	"time"

	taskdomain "example.com/taskservice/internal/domain/task"
)

type Scheduler struct {
	templateRepo    TemplateRepository
	taskRepo        Repository
	periodicityRepo PeriodicitySettingsRepository
	interval        time.Duration
	now             func() time.Time
}

// NewScheduler builds a scheduler that reactivates completed recurring tasks on a fixed interval.
func NewScheduler(
	templateRepo TemplateRepository,
	taskRepo Repository,
	periodicityRepo PeriodicitySettingsRepository,
	interval time.Duration,
) *Scheduler {
	return &Scheduler{
		templateRepo:    templateRepo,
		taskRepo:        taskRepo,
		periodicityRepo: periodicityRepo,
		interval:        interval,
		now:             func() time.Time { return time.Now().UTC() },
	}
}

// Start launches the background loop that periodically checks recurring tasks.
func (s *Scheduler) Start(ctx context.Context) {
	ticker := time.NewTicker(s.interval)
	go func() {
		s.processTasks(ctx)
		for {
			select {
			case <-ticker.C:
				s.processTasks(ctx)
			case <-ctx.Done():
				ticker.Stop()
				return
			}
		}
	}()
}

// processTasks reactivates completed recurring tasks whose next scheduled run is due.
func (s *Scheduler) processTasks(ctx context.Context) {
	tasks, err := s.taskRepo.List(ctx)
	if err != nil {
		log.Printf("failed to list tasks for recurring reactivation: %v", err)
		return
	}

	now := s.now()

	for i := range tasks {
		task := &tasks[i]
		if task.TemplateID == nil || task.Status != taskdomain.StatusDone {
			continue
		}

		template, err := s.templateRepo.GetByID(ctx, *task.TemplateID)
		if err != nil {
			log.Printf("failed to get recurring settings for task %d: %v", task.ID, err)
			continue
		}

		if !template.IsActive || template.NextRunAt == nil || template.NextRunAt.After(now) {
			continue
		}

		task.Status = taskdomain.StatusNew
		task.UpdatedAt = now

		if _, err := s.taskRepo.Update(ctx, task); err != nil {
			log.Printf("failed to reactivate recurring task %d: %v", task.ID, err)
			continue
		}

		template.Status = task.Status
		template.Title = task.Title
		template.Description = task.Description
		template.NextRunAt = nil
		template.UpdatedAt = now

		if _, err := s.templateRepo.Update(ctx, template); err != nil {
			log.Printf("failed to sync recurring settings for task %d: %v", task.ID, err)
		}
	}
}

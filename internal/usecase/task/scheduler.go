package task

import (
	"context"
	"log"
	"time"

	taskdomain "example.com/taskservice/internal/domain/task"
)

type Scheduler struct {
	templateRepo TemplateRepository
	taskRepo     Repository
	interval     time.Duration
	now          func() time.Time
}

// NewScheduler builds a scheduler that reactivates completed recurring tasks on a fixed interval.
func NewScheduler(
	templateRepo TemplateRepository,
	taskRepo Repository,
	interval time.Duration,
) *Scheduler {
	return &Scheduler{
		templateRepo: templateRepo,
		taskRepo:     taskRepo,
		interval:     interval,
		now:          func() time.Time { return time.Now().UTC() },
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
	now := s.now()
	templates, err := s.templateRepo.GetDueTemplates(ctx, now)
	if err != nil {
		log.Printf("failed to list due recurring templates: %v", err)
		return
	}

	for i := range templates {
		template := &templates[i]
		task, err := s.taskRepo.GetByTemplateID(ctx, template.ID)
		if err != nil {
			log.Printf("failed to get task for recurring template %d: %v", template.ID, err)
			continue
		}

		if task.Status != taskdomain.StatusDone {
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

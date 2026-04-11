package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	taskdomain "example.com/taskservice/internal/domain/task"
)

type TemplateRepository struct {
	pool *pgxpool.Pool
}

// NewTemplateRepository creates a PostgreSQL repository for recurring task templates.
func NewTemplateRepository(pool *pgxpool.Pool) *TemplateRepository {
	return &TemplateRepository{pool: pool}
}

// Create stores a recurring task template and returns the saved record.
func (r *TemplateRepository) Create(ctx context.Context, template *taskdomain.TaskTemplate) (*taskdomain.TaskTemplate, error) {
	var periodicityID *int64
	if template.PeriodicityID != nil {
		periodicityID = template.PeriodicityID
	}

	const query = `
		INSERT INTO task_templates (title, description, status, periodicity_id, next_run_at, is_active, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, title, description, status, periodicity_id, next_run_at, is_active, created_at, updated_at
	`

	now := time.Now().UTC()
	row := r.pool.QueryRow(ctx, query,
		template.Title,
		template.Description,
		template.Status,
		periodicityID,
		template.NextRunAt,
		template.IsActive,
		now,
		now,
	)

	return scanTemplate(row)
}

// GetByID loads a recurring task template by identifier.
func (r *TemplateRepository) GetByID(ctx context.Context, id int64) (*taskdomain.TaskTemplate, error) {
	const query = `
		SELECT id, title, description, status, periodicity_id, next_run_at, is_active, created_at, updated_at
		FROM task_templates
		WHERE id = $1
	`

	row := r.pool.QueryRow(ctx, query, id)
	return scanTemplate(row)
}

// GetDueTemplates loads active completed recurring templates whose next run is due.
func (r *TemplateRepository) GetDueTemplates(ctx context.Context, dueBefore time.Time) ([]taskdomain.TaskTemplate, error) {
	const query = `
		SELECT id, title, description, status, periodicity_id, next_run_at, is_active, created_at, updated_at
		FROM task_templates
		WHERE is_active = true
		  AND status = $1
		  AND next_run_at IS NOT NULL
		  AND next_run_at <= $2
		ORDER BY next_run_at ASC
	`

	rows, err := r.pool.Query(ctx, query, taskdomain.StatusDone, dueBefore.UTC())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	templates := make([]taskdomain.TaskTemplate, 0)
	for rows.Next() {
		template, err := scanTemplate(rows)
		if err != nil {
			return nil, err
		}

		templates = append(templates, *template)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return templates, nil
}

// Update persists the latest template state and returns the updated record.
func (r *TemplateRepository) Update(ctx context.Context, template *taskdomain.TaskTemplate) (*taskdomain.TaskTemplate, error) {
	const query = `
		UPDATE task_templates
		SET title = $1,
			description = $2,
			status = $3,
			periodicity_id = $4,
			next_run_at = $5,
			is_active = $6,
			updated_at = NOW()
		WHERE id = $7
		RETURNING id, title, description, status, periodicity_id, next_run_at, is_active, created_at, updated_at
	`

	row := r.pool.QueryRow(ctx, query,
		template.Title,
		template.Description,
		template.Status,
		template.PeriodicityID,
		template.NextRunAt,
		template.IsActive,
		template.ID,
	)

	return scanTemplate(row)
}

// SetActive toggles whether a recurring template can be scheduled again.
func (r *TemplateRepository) SetActive(ctx context.Context, id int64, isActive bool) error {
	const query = `
		UPDATE task_templates
		SET is_active = $1, updated_at = NOW()
		WHERE id = $2
	`

	result, err := r.pool.Exec(ctx, query, isActive, id)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return taskdomain.ErrNotFound
	}
	return nil
}

// Delete removes a recurring task template by identifier.
func (r *TemplateRepository) Delete(ctx context.Context, id int64) error {
	const query = `DELETE FROM task_templates WHERE id = $1`
	result, err := r.pool.Exec(ctx, query, id)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return taskdomain.ErrNotFound
	}
	return nil
}

type templateScanner interface {
	Scan(dest ...any) error
}

// scanTemplate converts a scanned row into a task template domain model.
func scanTemplate(scanner templateScanner) (*taskdomain.TaskTemplate, error) {
	var t taskdomain.TaskTemplate
	var periodicityID *int64
	var nextRunAt *time.Time
	var status string

	if err := scanner.Scan(
		&t.ID,
		&t.Title,
		&t.Description,
		&status,
		&periodicityID,
		&nextRunAt,
		&t.IsActive,
		&t.CreatedAt,
		&t.UpdatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, taskdomain.ErrNotFound
		}
		return nil, err
	}

	t.Status = taskdomain.Status(status)
	t.PeriodicityID = periodicityID
	t.NextRunAt = nextRunAt

	return &t, nil
}

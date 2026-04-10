package postgres

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	taskdomain "example.com/taskservice/internal/domain/task"
)

type PeriodicityRepository struct {
	pool *pgxpool.Pool
}

// NewPeriodicityRepository creates a PostgreSQL repository for recurrence settings.
func NewPeriodicityRepository(pool *pgxpool.Pool) *PeriodicityRepository {
	return &PeriodicityRepository{pool: pool}
}

// Create stores recurrence settings and returns the saved record.
func (r *PeriodicityRepository) Create(ctx context.Context, settings *taskdomain.PeriodicitySettings) (*taskdomain.PeriodicitySettings, error) {
	configJSON, err := json.Marshal(settings.Config)
	if err != nil {
		return nil, err
	}

	const query = `
		INSERT INTO periodicity_settings (type, config, created_at)
		VALUES ($1, $2, NOW())
		RETURNING id, type, config, created_at
	`

	row := r.pool.QueryRow(ctx, query, settings.Type, configJSON)

	var result taskdomain.PeriodicitySettings
	var configBytes []byte

	if err := row.Scan(&result.ID, &result.Type, &configBytes, &result.CreatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, taskdomain.ErrNotFound
		}
		return nil, err
	}

	if err := json.Unmarshal(configBytes, &result.Config); err != nil {
		return nil, err
	}

	return &result, nil
}

// GetByID loads recurrence settings by identifier.
func (r *PeriodicityRepository) GetByID(ctx context.Context, id int64) (*taskdomain.PeriodicitySettings, error) {
	const query = `
		SELECT id, type, config, created_at
		FROM periodicity_settings
		WHERE id = $1
	`

	row := r.pool.QueryRow(ctx, query, id)

	var result taskdomain.PeriodicitySettings
	var configBytes []byte

	if err := row.Scan(&result.ID, &result.Type, &configBytes, &result.CreatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, taskdomain.ErrNotFound
		}
		return nil, err
	}

	if err := json.Unmarshal(configBytes, &result.Config); err != nil {
		return nil, err
	}

	return &result, nil
}

// Delete removes recurrence settings by identifier.
func (r *PeriodicityRepository) Delete(ctx context.Context, id int64) error {
	const query = `DELETE FROM periodicity_settings WHERE id = $1`
	result, err := r.pool.Exec(ctx, query, id)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return taskdomain.ErrNotFound
	}
	return nil
}

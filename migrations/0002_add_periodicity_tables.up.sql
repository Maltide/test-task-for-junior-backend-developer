-- 0002_add_periodicity_tables.up.sql

-- periodicity_settings: справочник настроек периодичности
CREATE TABLE IF NOT EXISTS periodicity_settings (
    id BIGSERIAL PRIMARY KEY,
    type TEXT NOT NULL,
    config JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- task_templates: шаблоны периодических задач
CREATE TABLE IF NOT EXISTS task_templates (
    id BIGSERIAL PRIMARY KEY,
    title TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL,
    periodicity_id BIGINT REFERENCES periodicity_settings(id),
    next_run_at TIMESTAMPTZ,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Добавляем template_id в существующую таблицу tasks
ALTER TABLE tasks ADD COLUMN IF NOT EXISTS template_id BIGINT REFERENCES task_templates(id);

-- Индексы для оптимизации
CREATE INDEX IF NOT EXISTS idx_task_templates_next_run ON task_templates(next_run_at) WHERE is_active = true;
CREATE UNIQUE INDEX IF NOT EXISTS idx_task_templates_periodicity_id ON task_templates(periodicity_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_tasks_template_id ON tasks(template_id) WHERE template_id IS NOT NULL;
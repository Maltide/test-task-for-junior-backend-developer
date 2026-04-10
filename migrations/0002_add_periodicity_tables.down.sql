-- 0002_add_periodicity_tables.down.sql

DROP INDEX IF EXISTS idx_tasks_template_id;
DROP INDEX IF EXISTS idx_task_templates_next_run;
DROP INDEX IF EXISTS idx_task_templates_periodicity_id;
ALTER TABLE tasks DROP COLUMN IF EXISTS template_id;
DROP TABLE IF EXISTS task_templates;
DROP TABLE IF EXISTS periodicity_settings;
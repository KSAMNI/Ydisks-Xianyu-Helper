-- +goose Up
ALTER TABLE account_task_settings ADD COLUMN auto_flower_enabled INTEGER NOT NULL DEFAULT 0;
ALTER TABLE orders ADD COLUMN flower_requested_at VARCHAR(64) NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE orders DROP COLUMN flower_requested_at;
ALTER TABLE account_task_settings DROP COLUMN auto_flower_enabled;

-- +goose Up
ALTER TABLE cards ADD COLUMN unit_cost_cents BIGINT NOT NULL DEFAULT 0 CHECK (unit_cost_cents >= 0);
ALTER TABLE card_sale_records ADD COLUMN cost_cents BIGINT NOT NULL DEFAULT 0 CHECK (cost_cents >= 0);

-- +goose Down
ALTER TABLE card_sale_records DROP COLUMN cost_cents;
ALTER TABLE cards DROP COLUMN unit_cost_cents;

-- +goose Up
CREATE TABLE account_token_risk (
 cookie_id TEXT PRIMARY KEY REFERENCES cookies(id) ON DELETE CASCADE,
 fails INTEGER NOT NULL DEFAULT 0,
 last_failed_at BIGINT NOT NULL DEFAULT 0,
 next_try_at BIGINT NOT NULL DEFAULT 0,
 hard_blocked INTEGER NOT NULL DEFAULT 0,
 updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);
-- +goose Down
DROP TABLE account_token_risk;

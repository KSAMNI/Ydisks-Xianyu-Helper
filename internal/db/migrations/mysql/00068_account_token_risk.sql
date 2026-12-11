-- +goose Up
CREATE TABLE account_token_risk (
 cookie_id VARCHAR(255) PRIMARY KEY,
 fails INT NOT NULL DEFAULT 0,
 last_failed_at BIGINT NOT NULL DEFAULT 0,
 next_try_at BIGINT NOT NULL DEFAULT 0,
 hard_blocked INT NOT NULL DEFAULT 0,
 updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
 CONSTRAINT fk_account_token_risk_cookie FOREIGN KEY (cookie_id) REFERENCES cookies(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
-- +goose Down
DROP TABLE account_token_risk;

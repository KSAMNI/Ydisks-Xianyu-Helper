-- +goose Up
-- 人工审批只保存身份与版本；账号删除级联清理审批，历史修复审计保留。
CREATE TABLE order_ownership_approvals (
    order_id VARCHAR(128) PRIMARY KEY,
    user_id BIGINT NOT NULL,
    target_cookie_id VARCHAR(255) NOT NULL,
    expected_cookie_id VARCHAR(255) NOT NULL,
    expected_version INTEGER NOT NULL,
    approved_at BIGINT NOT NULL,
    FOREIGN KEY (target_cookie_id) REFERENCES cookies(id) ON DELETE CASCADE,
    FOREIGN KEY (expected_cookie_id) REFERENCES cookies(id) ON DELETE CASCADE
);
CREATE INDEX idx_order_ownership_approvals_target ON order_ownership_approvals(target_cookie_id);
ALTER TABLE order_ownership_repairs ADD COLUMN repair_kind VARCHAR(32) NOT NULL DEFAULT 'sold_sync';

-- +goose Down
ALTER TABLE order_ownership_repairs DROP COLUMN repair_kind;
DROP TABLE order_ownership_approvals;

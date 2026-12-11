-- +goose Up
-- 人工审批绑定旧归属与版本；真实卖家已售响应确认后才原子迁移。
CREATE TABLE order_ownership_approvals (
    order_id TEXT PRIMARY KEY,
    user_id BIGINT NOT NULL,
    target_cookie_id TEXT NOT NULL REFERENCES cookies(id) ON DELETE CASCADE,
    expected_cookie_id TEXT NOT NULL REFERENCES cookies(id) ON DELETE CASCADE,
    expected_version INTEGER NOT NULL,
    approved_at BIGINT NOT NULL
);
CREATE INDEX idx_order_ownership_approvals_target ON order_ownership_approvals(target_cookie_id);
ALTER TABLE order_ownership_repairs ADD COLUMN repair_kind TEXT NOT NULL DEFAULT 'sold_sync';

-- +goose Down
ALTER TABLE order_ownership_repairs DROP COLUMN repair_kind;
DROP TABLE order_ownership_approvals;

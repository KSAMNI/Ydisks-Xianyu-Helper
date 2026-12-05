-- +goose Up
-- 评价事实：逐张记录平台评价系统卡片“谁完成了评价”，并为聊天卡片补上可展示的评价分类。
-- 平台多类评价卡片（阶段码 10/11/12/20）的展示文案几乎相同，只有业务键能区分评价方向；
-- 该表是唯一可事后复盘的分类事实来源，不含 Cookie、Token 或任何凭证。
CREATE TABLE IF NOT EXISTS order_review_facts (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    cookie_id TEXT NOT NULL DEFAULT '',
    order_id TEXT NOT NULL DEFAULT '',
    item_id TEXT NOT NULL DEFAULT '',
    chat_id TEXT NOT NULL DEFAULT '',
    buyer_id TEXT NOT NULL DEFAULT '',
    stage_key TEXT NOT NULL DEFAULT '',
    stage_code TEXT NOT NULL DEFAULT '',
    actor TEXT NOT NULL DEFAULT '',
    confirm_with_receipt INTEGER NOT NULL DEFAULT 0,
    outcome TEXT NOT NULL DEFAULT '',
    reason TEXT NOT NULL DEFAULT '',
    fact_key TEXT NOT NULL,
    occurred_at TEXT NOT NULL DEFAULT '',
    source TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL,
    UNIQUE (cookie_id, fact_key)
);
CREATE INDEX IF NOT EXISTS idx_order_review_facts_order ON order_review_facts(cookie_id, order_id, occurred_at);

-- 聊天卡片分类：评价系统卡片入库时同时保存“谁完成了评价”，供前端在气泡上直接显示。
ALTER TABLE chat_messages ADD COLUMN review_actor TEXT NOT NULL DEFAULT '';
ALTER TABLE chat_messages ADD COLUMN review_stage TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE chat_messages DROP COLUMN review_stage;
ALTER TABLE chat_messages DROP COLUMN review_actor;
DROP TABLE IF EXISTS order_review_facts;

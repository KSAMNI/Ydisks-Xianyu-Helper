-- +goose Up
-- 评价事实：逐张记录平台评价系统卡片“谁完成了评价”，并为聊天卡片补上可展示的评价分类。
-- 平台多类评价卡片（阶段码 10/11/12/20）的展示文案几乎相同，只有业务键能区分评价方向；
-- 该表是唯一可事后复盘的分类事实来源，不含 Cookie、Token 或任何凭证。
CREATE TABLE IF NOT EXISTS order_review_facts (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    cookie_id VARCHAR(191) NOT NULL DEFAULT '',
    order_id VARCHAR(191) NOT NULL DEFAULT '',
    item_id VARCHAR(191) NOT NULL DEFAULT '',
    chat_id VARCHAR(191) NOT NULL DEFAULT '',
    buyer_id VARCHAR(191) NOT NULL DEFAULT '',
    stage_key VARCHAR(64) NOT NULL DEFAULT '',
    stage_code VARCHAR(16) NOT NULL DEFAULT '',
    actor VARCHAR(16) NOT NULL DEFAULT '',
    confirm_with_receipt INT NOT NULL DEFAULT 0,
    outcome VARCHAR(16) NOT NULL DEFAULT '',
    reason VARCHAR(64) NOT NULL DEFAULT '',
    fact_key VARCHAR(191) NOT NULL,
    occurred_at VARCHAR(40) NOT NULL DEFAULT '',
    source VARCHAR(16) NOT NULL DEFAULT '',
    created_at BIGINT NOT NULL,
    UNIQUE KEY uq_order_review_facts_key (cookie_id, fact_key),
    INDEX idx_order_review_facts_order (cookie_id, order_id, occurred_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 聊天卡片分类：评价系统卡片入库时同时保存“谁完成了评价”，供前端在气泡上直接显示。
ALTER TABLE chat_messages ADD COLUMN review_actor VARCHAR(16) NOT NULL DEFAULT '';
ALTER TABLE chat_messages ADD COLUMN review_stage VARCHAR(64) NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE chat_messages DROP COLUMN review_stage;
ALTER TABLE chat_messages DROP COLUMN review_actor;
DROP TABLE IF EXISTS order_review_facts;

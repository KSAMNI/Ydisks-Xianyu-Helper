-- +goose Up
-- 卡密组库存告急配置：剩余可用卡密行数低于该阈值（条）时向触发发货的账号发送一次库存告急通知，0 表示关闭。
ALTER TABLE cards ADD COLUMN stock_alert_threshold INTEGER NOT NULL DEFAULT 0;
-- 库存告急提醒状态：alerted=1 表示本轮跌破阈值已经提醒，补货回到阈值以上后重新武装为 0；
-- alert_sequence 在每次真正进入提醒状态时递增，用于生成稳定的通知幂等键。
CREATE TABLE IF NOT EXISTS card_stock_alerts (
    card_id BIGINT PRIMARY KEY,
    alerted INTEGER NOT NULL DEFAULT 0,
    alert_sequence BIGINT NOT NULL DEFAULT 0,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- +goose Down
DROP TABLE IF EXISTS card_stock_alerts;
ALTER TABLE cards DROP COLUMN stock_alert_threshold;

-- +goose Up
-- 评价赠品“一个订单只发一份”：动作级开关，默认关闭时仍按购买件数乘以每件份数发送。
ALTER TABLE automation_rule_actions ADD COLUMN single_gift_per_order INT NOT NULL DEFAULT 0 AFTER delivery_template_id;

-- +goose Down
ALTER TABLE automation_rule_actions DROP COLUMN single_gift_per_order;

package automation

import (
	"encoding/json"
	"errors"
)

// reviewGiftWindowMaxHours 是评价赠品时间窗允许配置的最大小时数（一年），与规则页输入上限一致。
const reviewGiftWindowMaxHours = 8760

// validateReviewGiftWindowConfig 校验评价赠品时间窗配置：只允许评价赠品规则使用，
// 且必须是 0 到 8760 之间的整数小时；0 或省略表示不限制。
func validateReviewGiftWindowConfig(triggerType, configJSON string) error {
	// cfg 保存规则配置中与评价赠品时间窗相关的原始值。
	var cfg struct {
		// ReviewGiftMaxHours 是付款到买家评价允许的最大小时数。
		ReviewGiftMaxHours json.RawMessage `json:"review_gift_max_hours"`
	}
	if json.Unmarshal([]byte(configJSON), &cfg) != nil {
		return errors.New("规则配置必须是 JSON 对象")
	}
	if len(cfg.ReviewGiftMaxHours) == 0 || string(cfg.ReviewGiftMaxHours) == "null" {
		return nil
	}
	// hours 是解析后的时间窗小时数。
	var hours int
	if json.Unmarshal(cfg.ReviewGiftMaxHours, &hours) != nil {
		return errors.New("评价赠品时间窗必须是整数小时")
	}
	if hours < 0 || hours > reviewGiftWindowMaxHours {
		return errors.New("评价赠品时间窗必须在 0 到 8760 小时之间")
	}
	if hours > 0 && triggerType != TriggerBuyerReviewed {
		return errors.New("评价赠品时间窗仅适用于评价后发送赠品规则")
	}
	return nil
}

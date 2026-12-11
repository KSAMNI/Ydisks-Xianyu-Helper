package automation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"xianyu-go/internal/db"
)

// reviewGiftWindowMaxHours 是时间窗允许配置的最大小时数（一年），与规则页输入上限保持一致。
const reviewGiftWindowMaxHours = 8760

// reviewGiftWindowDecision 表示评价赠品时间窗门禁的判定结果。
type reviewGiftWindowDecision struct {
	// Blocked 表示当前评价已超出允许的时间窗或无法证明在窗口内，禁止发送赠品。
	Blocked bool
	// Reason 是写入审计和日志的中文原因，不包含凭证、卡密或买家隐私。
	Reason string
}

// reviewGiftWindowHours 从规则配置中读取评价赠品时间窗小时数。
// 返回值 hours 为 0 表示不限制；valid 为 false 表示配置非法，调用方必须按失败关闭处理。
func reviewGiftWindowHours(configJSON string) (int, bool) {
	// 规则配置为空表示历史规则没有时间窗配置，按不限制处理。
	if strings.TrimSpace(configJSON) == "" {
		return 0, true
	}
	// cfg 保存规则配置中与赠品时间窗相关的字段。
	var cfg struct {
		// ReviewGiftMaxHours 是付款到买家评价允许的最大小时数。
		ReviewGiftMaxHours int `json:"review_gift_max_hours"`
	}
	if json.Unmarshal([]byte(configJSON), &cfg) != nil {
		// 配置已损坏时无法证明时间窗，必须按非法配置失败关闭。
		return 0, false
	}
	if cfg.ReviewGiftMaxHours == 0 {
		return 0, true
	}
	if cfg.ReviewGiftMaxHours < 0 || cfg.ReviewGiftMaxHours > reviewGiftWindowMaxHours {
		return 0, false
	}
	return cfg.ReviewGiftMaxHours, true
}

// parseAutomationEventTime 解析订单事件时间列：生产写入 RFC3339Nano，同时兼容无时区的历史文本。
func parseAutomationEventTime(raw string) (time.Time, error) {
	// value 是去掉首尾空白后的事件时间文本。
	value := strings.TrimSpace(raw)
	if value == "" {
		return time.Time{}, errors.New("事件时间为空")
	}
	for /* layout 表示待尝试的时间格式。 */ _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05"} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, fmt.Errorf("无法解析事件时间 %q", value)
}

// reviewGiftWindowGate 判断评价赠品任务是否超出付款到评价的允许时间窗。
// 它只读取本地订单时间事实，不访问平台接口；无法证明在窗口内时按阻止处理。
func (c *Center) reviewGiftWindowGate(ctx context.Context, task Task, rule db.AutomationRule) (reviewGiftWindowDecision, error) {
	if task.TriggerType != TriggerBuyerReviewed {
		return reviewGiftWindowDecision{}, nil
	}
	// 明确人工补发沿用已有人工覆盖语义；仅绕过评价时间窗，不伪造 WS 评价或绕过其他准入。
	if task.Source == "manual" {
		return reviewGiftWindowDecision{}, nil
	}
	// hours、valid 保存时间窗小时数和配置合法性。
	hours, valid := reviewGiftWindowHours(rule.ConfigJSON)
	if !valid {
		return reviewGiftWindowDecision{Blocked: true, Reason: "评价赠品时间窗配置无效，请在自动化规则页重新保存"}, nil
	}
	if hours == 0 {
		return reviewGiftWindowDecision{}, nil
	}
	if c == nil || c.store == nil || c.store.Orders == nil {
		return reviewGiftWindowDecision{Blocked: true, Reason: "无法读取订单时间事实，按超出时间窗处理"}, nil
	}
	if strings.TrimSpace(task.OrderID) == "" {
		return reviewGiftWindowDecision{Blocked: true, Reason: fmt.Sprintf("缺少订单号，无法验证 %d 小时评价时间窗", hours)}, nil
	}
	// order、err 保存本地订单时间事实与读取错误。
	order, err := c.store.Orders.Get(ctx, task.OrderID)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			return reviewGiftWindowDecision{Blocked: true, Reason: "本地缺少订单时间事实，无法验证评价时间窗"}, nil
		}
		return reviewGiftWindowDecision{}, err
	}
	if order == nil {
		return reviewGiftWindowDecision{Blocked: true, Reason: "本地缺少订单时间事实，无法验证评价时间窗"}, nil
	}
	// paidAt、paidErr 是付款事件时间及其解析错误。
	paidAt, paidErr := parseAutomationEventTime(order.PaidAt)
	// reviewedAt、reviewedErr 是买家评价事件时间及其解析错误。
	reviewedAt, reviewedErr := parseAutomationEventTime(order.BuyerReviewedAt)
	if paidErr != nil || reviewedErr != nil {
		return reviewGiftWindowDecision{Blocked: true, Reason: "缺少付款或评价时间事实，无法验证评价时间窗"}, nil
	}
	// elapsed 是付款到买家评价的实际间隔。
	elapsed := reviewedAt.Sub(paidAt)
	if elapsed < 0 {
		return reviewGiftWindowDecision{Blocked: true, Reason: "评价时间早于付款时间，无法验证评价时间窗"}, nil
	}
	if elapsed > time.Duration(hours)*time.Hour {
		return reviewGiftWindowDecision{Blocked: true, Reason: fmt.Sprintf("评价距付款约 %.1f 小时，超过允许的 %d 小时", elapsed.Hours(), hours)}, nil
	}
	return reviewGiftWindowDecision{}, nil
}

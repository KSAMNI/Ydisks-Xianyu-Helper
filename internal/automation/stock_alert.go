package automation

import (
	"context"
	"fmt"
	"strings"
	"time"

	"xianyu-go/internal/db"
)

// notifyStockAlerts 在自动化运行成功后评估本次动作计划涉及的数据卡密组库存，跌破阈值时向触发发货的账号发送一次库存告急通知。
// ctx 控制本地数据库读写与通知入队；只读本地数据库并写入通知 outbox，不产生任何平台请求；
// 评估或入队失败只记录警告，不影响已经完成的发货结果，下一次成功发货会再次评估。
func (c *Center) notifyStockAlerts(ctx context.Context, task Task) {
	if c == nil || c.store == nil || c.store.Cards == nil || ctx == nil {
		return
	}
	// notifier 是当前通知器；为空或不支持库存告急能力时跳过，保持旧调用方兼容。
	notifier := c.dependencies.notifier
	if notifier == nil {
		return
	}
	// capable、ok 保存通知器是否具备库存告急通知能力。
	capable, ok := notifier.(stockAlertNotifier)
	if !ok {
		return
	}
	// cardIDs 是本次运行动作计划中可能消费库存的卡密组标识，已去重并按出现顺序排列。
	cardIDs := automationPlanCardIDs(task.ActionPlan)
	// cardID 是当前待评估的卡密组标识。
	for _, cardID := range cardIDs {
		// alert、err 保存卡密组库存告急评估结果及错误；读取失败只记录警告，下一次发货成功时会再次评估。
		alert, err := c.store.Cards.EvaluateStockAlert(ctx, cardID)
		if err != nil {
			if c.logger != nil {
				c.logger.Warn("评估卡密库存告急失败", "card_id", cardID, "account", task.AccountID, "err", err)
			}
			continue
		}
		if !alert.Alerted {
			continue
		}
		// idempotencyKey 绑定卡密组和告警序号，保证同一轮告急在通知 outbox 中只入队一次。
		idempotencyKey := fmt.Sprintf("card-stock-alert:%d:%d", alert.CardID, alert.Sequence)
		capable.NotifyStockLow(ctx, task.AccountID, alert.CardID, alert.CardName, alert.Remaining, alert.Threshold, idempotencyKey)
	}
}

// automationPlanCardIDs 从运行冻结的动作计划中收集可能消费库存的卡密组标识。
// 发送卡密动作取 CardID，发送模板动作取每个模板变量绑定的卡密组；结果去重并保持出现顺序。
func automationPlanCardIDs(plan []db.AutomationAction) []int64 {
	// ids 保存按出现顺序去重后的卡密组标识。
	ids := make([]int64, 0, len(plan))
	// seen 记录已经收集的卡密组标识，避免同一卡密组被多个动作或变量重复评估。
	seen := make(map[int64]bool, len(plan))
	// action 是当前遍历的冻结动作。
	for _, action := range plan {
		if action.ActionType == ActionSendCard && action.CardID > 0 && !seen[action.CardID] {
			seen[action.CardID] = true
			ids = append(ids, action.CardID)
		}
		if action.ActionType != ActionSendTemplate {
			continue
		}
		// binding 是当前模板动作的变量绑定；只有绑定了卡密组的变量会消费库存。
		for _, binding := range action.TemplateBindings {
			if binding.CardID > 0 && !seen[binding.CardID] {
				seen[binding.CardID] = true
				ids = append(ids, binding.CardID)
			}
		}
	}
	return ids
}

// runNotificationFields 汇总自动化终态通知的补充展示字段，只包含非敏感的买家、订单、商品、规格、数量、金额与时间信息。
// ctx 控制本地数据库查询；查询失败时跳过对应字段，不影响运行结果和通知入队。
func (c *Center) runNotificationFields(ctx context.Context, task Task) map[string]string {
	// fields 保存已补齐的中文标签展示字段；键不存在时通知只展示默认基础字段。
	fields := make(map[string]string, 8)
	// orderID 是去除首尾空白后的订单号；为空时通知不展示订单号字段。
	if orderID := strings.TrimSpace(task.OrderID); orderID != "" {
		fields["订单号"] = orderID
	}
	// buyerName 是买家昵称；存在时与买家ID合并展示，缺失时保留默认的仅ID展示。
	buyerName := strings.TrimSpace(task.BuyerNickname)
	if buyerName != "" {
		// buyerID 是去除首尾空白后的买家标识；存在时与买家昵称合并展示，缺失时只展示昵称。
		if buyerID := strings.TrimSpace(task.BuyerID); buyerID != "" {
			fields["买家"] = fmt.Sprintf("%s (ID: %s)", buyerName, buyerID)
		} else {
			fields["买家"] = buyerName
		}
	}
	// spec 是规格名与规格值组合后的可读文本；两者都为空时不展示规格字段。
	if spec := notificationSpecLabel(task); spec != "" {
		fields["规格"] = spec
	}
	// quantity 是去除首尾空白后的购买数量文本；为空时不展示数量字段。
	if quantity := strings.TrimSpace(task.Quantity); quantity != "" {
		fields["数量"] = quantity
	}
	// amount 是去除首尾空白后的订单金额文本；为空时不展示金额字段。
	if amount := strings.TrimSpace(task.Amount); amount != "" {
		fields["金额"] = amount
	}
	if c == nil || c.store == nil {
		return fields
	}
	// title 是本地商品标题；未同步或读取失败时省略商品字段，保留默认的商品ID字段。
	if title := c.itemTitleForNotification(ctx, task); title != "" {
		// itemID 是去除首尾空白后的商品标识；存在时与商品标题合并展示，缺失时只展示标题。
		if itemID := strings.TrimSpace(task.ItemID); itemID != "" {
			fields["商品"] = fmt.Sprintf("%s (ID: %s)", title, itemID)
		} else {
			fields["商品"] = title
		}
	}
	// label、value 是随触发类型变化的订单时间字段中文标签及其展示值；任一为空时省略时间字段。
	if label, value := c.orderTimeForNotification(ctx, task); label != "" && value != "" {
		fields[label] = value
	}
	return fields
}

// notificationSpecLabel 把规格名与规格值组合为可读的规格展示文本；两者都为空时返回空串。
func notificationSpecLabel(task Task) string {
	// specName 是去除首尾空白后的规格名，用于拼接规格展示文本的前半部分。
	specName := strings.TrimSpace(task.SpecName)
	// specValue 是去除首尾空白后的规格值，规格名为空时单独作为展示文本。
	specValue := strings.TrimSpace(task.SpecValue)
	switch {
	case specName != "" && specValue != "":
		return specName + "：" + specValue
	case specValue != "":
		return specValue
	default:
		return specName
	}
}

// itemTitleForNotification 读取本地商品标题用于通知展示；账号或商品标识缺失、查询失败时返回空串。
func (c *Center) itemTitleForNotification(ctx context.Context, task Task) string {
	if c == nil || c.store == nil || c.store.Items == nil {
		return ""
	}
	// accountID 是去除首尾空白后的账号标识，用于定位本地商品记录归属的账号。
	accountID := strings.TrimSpace(task.AccountID)
	// itemID 是去除首尾空白后的商品标识，与账号标识共同作为读取本地商品标题的键。
	itemID := strings.TrimSpace(task.ItemID)
	if accountID == "" || itemID == "" {
		return ""
	}
	// item、err 保存本地商品记录及读取错误；错误只跳过展示字段。
	item, err := c.store.Items.Get(ctx, accountID, itemID)
	if err != nil || item == nil {
		return ""
	}
	return strings.TrimSpace(item.ItemTitle)
}

// orderTimeForNotification 返回与触发类型匹配的订单时间标签和展示值：付款发货取付款时间、评价赠品取评价时间，其他取订单创建时间。
// 订单不存在、字段为空或时间文本为空时返回空值，通知不展示时间字段。
func (c *Center) orderTimeForNotification(ctx context.Context, task Task) (label, value string) {
	if c == nil || c.store == nil || c.store.Orders == nil {
		return "", ""
	}
	// orderID 是去除首尾空白后的订单号，用于读取本地订单时间字段；为空时无法展示时间。
	orderID := strings.TrimSpace(task.OrderID)
	if orderID == "" {
		return "", ""
	}
	// order、err 保存本地订单记录及读取错误；错误只跳过时间字段。
	order, err := c.store.Orders.Get(ctx, orderID)
	if err != nil || order == nil {
		return "", ""
	}
	switch task.TriggerType {
	case TriggerOrderPaid:
		return "付款时间", formatNotificationTime(order.PaidAt)
	case TriggerBuyerReviewed:
		return "评价时间", formatNotificationTime(order.BuyerReviewedAt)
	default:
		return "订单时间", formatNotificationTime(order.CreatedAt)
	}
}

// formatNotificationTime 把订单时间列（RFC3339 UTC 文本或数据库时间文本）转换为通知展示的本地时间文本。
// 空值返回空串；RFC3339 解析成功时按本地时区格式化为 2006-01-02 15:04:05，其他文本原样返回去空白结果。
func formatNotificationTime(raw string) string {
	// trimmed 是去除首尾空白后的订单时间原文；为空时直接返回空串，不展示时间字段。
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	// parsed、err 保存 RFC3339 时间解析结果及错误；数据库历史文本解析失败时保持原文展示。
	parsed, err := time.Parse(time.RFC3339Nano, trimmed)
	if err != nil {
		return trimmed
	}
	return parsed.Local().Format("2006-01-02 15:04:05")
}

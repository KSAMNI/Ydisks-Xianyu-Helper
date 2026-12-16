package notify

import (
	"context"
	"strings"
	"testing"
)

// TestNotifyStockLowQueuesOnceForSubscribedChannel 验证库存告急通知按独立事件类别入队、同一告警键只入队一次，且正文不含卡密内容。
func TestNotifyStockLowQueuesOnceForSubscribedChannel(t *testing.T) {
	// store、cleanup 保存本测试的 SQLite 通知存储与关闭责任。
	store, cleanup := newNotifyStoreBare(t)
	defer cleanup()
	// ctx 约束通知入队操作，不携带网络或账号凭证。
	ctx := context.Background()
	// stockChannelID 保存只订阅库存告急类别的渠道主键。
	stockChannelID := addWebhookChannel(t, store, "cid", "库存渠道", "http://127.0.0.1:1")
	// paidChannelID 保存只订阅付款发货类别的渠道主键，用于验证类别互不串扰。
	paidChannelID := addWebhookChannel(t, store, "cid", "付款渠道", "http://127.0.0.1:1")
	// err 保存把库存渠道订阅改写为仅库存告急类别的数据库错误。
	if _, err := store.DB.ExecContext(ctx, `UPDATE notification_channels SET event_types=? WHERE id=?`, `["`+EventStockLow+`"]`, stockChannelID); err != nil {
		t.Fatalf("设置库存渠道订阅失败: %v", err)
	}
	// err 保存把付款渠道订阅改写为仅付款发货类别的数据库错误。
	if _, err := store.DB.ExecContext(ctx, `UPDATE notification_channels SET event_types=? WHERE id=?`, `["`+EventAutomationOrderPaid+`"]`, paidChannelID); err != nil {
		t.Fatalf("设置付款渠道订阅失败: %v", err)
	}
	// notifier 保存未启动 worker 的真实 outbox 通知器；带稳定幂等键的通知必须写入 outbox。
	notifier := New("cid", store, nil)
	notifier.NotifyStockLow(ctx, "cid", 7, "库存组A", 2, 10, "card-stock-alert:7:1")
	notifier.NotifyStockLow(ctx, "cid", 7, "库存组A", 2, 10, "card-stock-alert:7:1")
	// row 保存库存渠道入队记录的正文与事件类别；count 保存同一渠道的消息数量。
	var rowBody, rowType string
	// stockCount 保存库存渠道入队的消息数量；paidCount 保存付款渠道入队的消息数量，用于验证类别互不串扰。
	var stockCount, paidCount int
	// err 保存统计库存渠道 outbox 消息数量时的数据库查询错误。
	if err := store.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM notification_outbox WHERE channel_id=?`, stockChannelID).Scan(&stockCount); err != nil {
		t.Fatalf("统计库存渠道消息失败: %v", err)
	}
	// err 保存读取库存渠道入队正文与事件类别时的数据库查询错误。
	if err := store.DB.QueryRowContext(ctx, `SELECT body,event_type FROM notification_outbox WHERE channel_id=?`, stockChannelID).Scan(&rowBody, &rowType); err != nil {
		t.Fatalf("读取库存渠道消息失败: %v", err)
	}
	// err 保存统计付款渠道 outbox 消息数量时的数据库查询错误。
	if err := store.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM notification_outbox WHERE channel_id=?`, paidChannelID).Scan(&paidCount); err != nil {
		t.Fatalf("统计付款渠道消息失败: %v", err)
	}
	if stockCount != 1 || paidCount != 0 {
		t.Fatalf("库存告急入队数量异常: stock=%d paid=%d", stockCount, paidCount)
	}
	if rowType != EventStockLow {
		t.Fatalf("库存告急事件类别=%q want %q", rowType, EventStockLow)
	}
	// want 是正文中必须出现的关键字（标题、卡密组名称、剩余条数与阈值条数）。
	for _, want := range []string{"库存告急", "库存组A", "2 条", "10 条"} {
		if !strings.Contains(rowBody, want) {
			t.Fatalf("库存告急正文缺少 %q: %s", want, rowBody)
		}
	}
	// 无效输入与空卡密组名称回退分支。
	notifier.NotifyStockLow(ctx, "", 7, "库存组A", 2, 10, "card-stock-alert:7:2")
	notifier.NotifyStockLow(ctx, "cid", 0, "库存组A", 2, 10, "card-stock-alert:7:3")
	notifier.NotifyStockLow(ctx, "cid", 7, "库存组A", 2, 10, " ")
	notifier.NotifyStockLow(ctx, "cid", 8, "  ", 1, 5, "card-stock-alert:8:1")
	// fallbackBody 保存空名称回退后的正文。
	var fallbackBody string
	// err 保存读取空名称回退消息正文时的数据库查询错误。
	if err := store.DB.QueryRowContext(ctx, `SELECT body FROM notification_outbox WHERE idempotency_key=?`, "card-stock-alert:8:1").Scan(&fallbackBody); err != nil {
		t.Fatalf("读取空名称回退消息失败: %v", err)
	}
	if !strings.Contains(fallbackBody, "卡密组 #8") {
		t.Fatalf("空名称应回退为带标识的默认名称: %s", fallbackBody)
	}
	// nilNotifier 验证空通知器调用不会 panic。
	var nilNotifier *Notifier
	nilNotifier.NotifyStockLow(ctx, "cid", 7, "库存组A", 2, 10, "card-stock-alert:7:4")
}

// TestAutomationRunDetailFieldsEnrichNotification 验证带补充字段的自动化通知覆盖默认买家展示并追加订单、商品、规格、数量、金额与时间字段。
func TestAutomationRunDetailFieldsEnrichNotification(t *testing.T) {
	// store、cleanup 保存本测试的 SQLite 通知存储与关闭责任。
	store, cleanup := newNotifyStoreBare(t)
	defer cleanup()
	// ctx 约束通知入队与查询操作。
	ctx := context.Background()
	// channelID 保存订阅付款发货的渠道主键。
	channelID := addWebhookChannel(t, store, "cid", "付款渠道", "http://127.0.0.1:1")
	// err 保存把渠道订阅改写为仅付款发货类别的数据库错误。
	if _, err := store.DB.ExecContext(ctx, `UPDATE notification_channels SET event_types=? WHERE id=?`, `["`+EventAutomationOrderPaid+`"]`, channelID); err != nil {
		t.Fatalf("设置付款渠道订阅失败: %v", err)
	}
	// notifier 保存真实 outbox 通知器。
	notifier := New("cid", store, nil)
	// fields 是自动化层补充的中文标签展示字段。
	fields := map[string]string{
		"":     "空键应被忽略",
		"买家":   "小明 (ID: buyer-1)",
		"订单号":  "order-1",
		"商品":   "测试商品 (ID: item-1)",
		"规格":   "套餐：标准",
		"数量":   "2",
		"金额":   "19.90",
		"付款时间": "2026-10-10 10:00:00",
	}
	notifier.NotifyAutomationRunForTriggerDetail(ctx, "order_paid", 101, "cid", "buyer-1", "item-1", "success", "✅ 付款发货成功（订单 order-1，已发送 2 条）", "chat-1", fields)
	// body 保存入队的渲染正文。
	var body string
	// err 保存读取带补充字段的自动化通知正文时的数据库查询错误。
	if err := store.DB.QueryRowContext(ctx, `SELECT body FROM notification_outbox WHERE channel_id=? AND idempotency_key=?`, channelID, "automation-run:101:success").Scan(&body); err != nil {
		t.Fatalf("读取自动化明细通知失败: %v", err)
	}
	// want 是补充字段通知正文中必须出现的字段渲染片段，覆盖买家、订单、商品、规格、数量、金额、时间及默认标识字段。
	for _, want := range []string{"买家: 小明 (ID: buyer-1)", "订单号: order-1", "商品: 测试商品 (ID: item-1)", "规格: 套餐：标准", "数量: 2", "金额: 19.90", "付款时间: 2026-10-10 10:00:00", "商品ID: item-1", "聊天ID: chat-1"} {
		if !strings.Contains(body, want) {
			t.Fatalf("明细通知缺少 %q: %s", want, body)
		}
	}
	if strings.Contains(body, "结果:") {
		t.Fatalf("自动化通知不应在字段与正文重复渲染结果: %s", body)
	}
	// 旧统一入口使用 delivery_result 类别，因此渠道同时订阅旧交易类别后再验证补充字段。
	if _, err := store.DB.ExecContext(ctx, `UPDATE notification_channels SET event_types=? WHERE id=?`, `["`+EventAutomationOrderPaid+`","`+EventDeliveryResult+`"]`, channelID); err != nil {
		t.Fatalf("设置旧交易类别订阅失败: %v", err)
	}
	notifier.NotifyAutomationRunDetail(ctx, 102, "cid", "buyer-2", "item-2", "success", "✅ 评价赠品成功（订单 order-2，已发送 1 条）", "chat-2", map[string]string{"订单号": "order-2"})
	// legacyBody 保存旧统一入口渲染的正文。
	var legacyBody string
	// err 保存读取旧统一入口渲染正文时的数据库查询错误。
	if err := store.DB.QueryRowContext(ctx, `SELECT body FROM notification_outbox WHERE channel_id=? AND idempotency_key=?`, channelID, "automation-run:102:success").Scan(&legacyBody); err != nil {
		t.Fatalf("读取旧统一入口通知失败: %v", err)
	}
	if !strings.Contains(legacyBody, "订单号: order-2") || !strings.Contains(legacyBody, "买家: (ID: buyer-2)") {
		t.Fatalf("旧统一入口补充字段异常: %s", legacyBody)
	}
}

// TestPrepareAutomationRunOutboxDetailIncludesFields 验证事务内 outbox 计算支持补充字段，并保留旧入口的基础字段行为。
func TestPrepareAutomationRunOutboxDetailIncludesFields(t *testing.T) {
	// store、cleanup 保存本测试的 SQLite 通知存储与关闭责任。
	store, cleanup := newNotifyStoreBare(t)
	defer cleanup()
	// ctx 约束 outbox 计算与渠道查询操作。
	ctx := context.Background()
	// channelID 保存订阅付款发货的渠道主键。
	channelID := addWebhookChannel(t, store, "cid", "付款渠道", "http://127.0.0.1:1")
	// err 保存把渠道订阅改写为仅付款发货类别的数据库错误。
	if _, err := store.DB.ExecContext(ctx, `UPDATE notification_channels SET event_types=? WHERE id=?`, `["`+EventAutomationOrderPaid+`"]`, channelID); err != nil {
		t.Fatalf("设置付款渠道订阅失败: %v", err)
	}
	// notifier 保存真实 outbox 通知器。
	notifier := New("cid", store, nil)
	// messages、err 保存带补充字段的事务内 outbox 记录及计算错误。
	messages, err := notifier.PrepareAutomationRunOutboxDetail(ctx, "order_paid", 201, "cid", "buyer-1", "item-1", "needs_review", "⚠️ 需要人工处理", "chat-1", map[string]string{"订单号": "order-1", "买家": "小明 (ID: buyer-1)"})
	if err != nil || len(messages) != 1 {
		t.Fatalf("事务内 outbox 计算失败: messages=%d err=%v", len(messages), err)
	}
	if messages[0].IdempotencyKey != "automation-run:201:needs_review" || messages[0].EventType != EventManualInterventionRequired {
		t.Fatalf("人工处理 outbox 元数据异常: %+v", messages[0])
	}
	// want 是事务内 outbox 正文中必须出现的补充字段渲染片段。
	for _, want := range []string{"订单号: order-1", "买家: 小明 (ID: buyer-1)"} {
		if !strings.Contains(messages[0].Body, want) {
			t.Fatalf("事务内 outbox 正文缺少 %q: %s", want, messages[0].Body)
		}
	}
	// legacyMessages、legacyErr 保存旧入口计算的 outbox 记录及错误。
	legacyMessages, legacyErr := notifier.PrepareAutomationRunOutbox(ctx, "order_paid", 202, "cid", "buyer-2", "item-2", "success", "✅ 付款发货成功", "chat-2")
	if legacyErr != nil || len(legacyMessages) != 1 {
		t.Fatalf("旧入口 outbox 计算失败: messages=%d err=%v", len(legacyMessages), legacyErr)
	}
	if !strings.Contains(legacyMessages[0].Body, "买家: (ID: buyer-2)") {
		t.Fatalf("旧入口应保留默认买家字段: %s", legacyMessages[0].Body)
	}
}

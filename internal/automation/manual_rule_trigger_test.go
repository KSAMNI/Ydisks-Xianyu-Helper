package automation

import (
	"context"
	"errors"
	"testing"
	"time"

	"xianyu-go/internal/db"
)

// manualRuleFixture 保存人工触发规则测试共用的数据库夹具。
type manualRuleFixture struct {
	// store 是隔离的测试数据库仓储。
	store *db.Store
	// ctx 是测试共用的上下文。
	ctx context.Context
	// cardID 是赠品与发货动作使用的文本卡密组。
	cardID int64
	// userID 是规则所属用户。
	userID int64
}

// newManualRuleFixture 创建测试数据库、账号和文本卡密组。
func newManualRuleFixture(t *testing.T) (manualRuleFixture, func()) {
	t.Helper()
	// store、cleanup 保存测试数据库和清理函数。
	store, cleanup := newAutomationTestStore(t)
	// ctx 是测试共用的上下文。
	ctx := context.Background()
	// admin 是规则和卡密组的所有者。
	admin, err := store.Users.GetByUsername(ctx, "admin")
	if err != nil {
		cleanup()
		t.Fatal(err)
	}
	// cardID 是赠品与发货动作使用的文本卡密组。
	cardID, err := store.Cards.Create(ctx, &db.CardFull{Name: "赠品", Type: "text", TextContent: "赠品码", Enabled: true, UserID: admin.ID})
	if err != nil {
		cleanup()
		t.Fatal(err)
	}
	return manualRuleFixture{store: store, ctx: ctx, cardID: cardID, userID: admin.ID}, cleanup
}

// seedManualRuleOrder 写入一条带指定付款与评价时间的订单事实。
func seedManualRuleOrder(t *testing.T, fixture manualRuleFixture, orderID string, paidAt, reviewedAt time.Time) *db.Order {
	t.Helper()
	// err 保存订单事实写入错误。
	if err := fixture.store.Orders.Upsert(fixture.ctx, orderID, db.OrderUpsertOpts{CookieID: "cid", ItemID: "gift-item", ChatID: "chat", BuyerID: "buyer"}); err != nil {
		t.Fatal(err)
	}
	// paidText、reviewedText 是写入订单的事件时间文本，零值写空串表示缺失。
	paidText, reviewedText := "", ""
	if !paidAt.IsZero() {
		paidText = paidAt.Format(time.RFC3339Nano)
	}
	if !reviewedAt.IsZero() {
		reviewedText = reviewedAt.Format(time.RFC3339Nano)
	}
	// err 保存订单事件时间写入错误。
	if _, err := fixture.store.DB.ExecContext(fixture.ctx, `UPDATE orders SET paid_at=?,buyer_reviewed_at=? WHERE order_id=?`, paidText, reviewedText, orderID); err != nil {
		t.Fatal(err)
	}
	// order、err 保存回读的订单事实。
	order, err := fixture.store.Orders.Get(fixture.ctx, orderID)
	if err != nil {
		t.Fatal(err)
	}
	return order
}

// TestManualRuleTriggerBypassesReviewWindow 验证人工触发评价赠品规则时绕过付款到评价时间窗。
func TestManualRuleTriggerBypassesReviewWindow(t *testing.T) {
	// fixture、cleanup 保存测试夹具与清理函数。
	fixture, cleanup := newManualRuleFixture(t)
	defer cleanup()
	// ruleID 是开启 1 小时时间窗的评价赠品规则。
	ruleID, err := fixture.store.Automation.Create(fixture.ctx, db.AutomationRuleInput{
		UserID: fixture.userID, CookieID: "cid", ItemID: "gift-item", Name: "评价赠品时间窗", TriggerType: TriggerBuyerReviewed,
		Enabled: true, Priority: 100, ConfigJSON: `{"review_gift_max_hours":1}`,
		Actions: []db.AutomationActionInput{{ActionType: ActionSendCard, CardID: fixture.cardID, DeliveryCount: 1, Enabled: true, SortOrder: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	// base 是构造超时时间差的基准时间。
	base := time.Date(2026, 3, 1, 8, 0, 0, 0, time.UTC)
	// order 是评价距付款 48 小时的订单，自动流程会被时间窗拦住。
	order := seedManualRuleOrder(t, fixture, "manual-gift-order", base, base.Add(48*time.Hour))
	// rule 是待人工触发的规则。
	rule, err := fixture.store.Automation.Get(fixture.ctx, ruleID)
	if err != nil {
		t.Fatal(err)
	}
	// sender 记录人工触发实际发送的消息。
	sender := &testSender{}
	// center 使用真实运行协调器执行人工触发。
	center := New(fixture.store, testSenderProvider{sender: sender}, nil)
	// sent、runErr 保存人工触发结果。
	sent, runErr := center.ManualRuleTrigger(fixture.ctx, order, *rule)
	if runErr != nil || sent != 1 || len(sender.texts) != 1 {
		t.Fatalf("人工触发应绕过时间窗并发送一份赠品: sent=%d texts=%v err=%v", sent, sender.texts, runErr)
	}
	// 第二次人工触发必须被幂等键拒绝，避免重复发放。
	if _, againErr := center.ManualRuleTrigger(fixture.ctx, order, *rule); !errors.Is(againErr, ErrManualRuleActive) {
		t.Fatalf("重复人工触发应被拒绝: %v", againErr)
	}
}

// TestManualRuleTriggerPaidRule 验证人工触发付款发货规则时发送卡密并强制确认发货动作。
func TestManualRuleTriggerPaidRule(t *testing.T) {
	// fixture、cleanup 保存测试夹具与清理函数。
	fixture, cleanup := newManualRuleFixture(t)
	defer cleanup()
	// ruleID 是只包含发卡动作、显式停用确认发货的付款发货规则，避免测试依赖平台确认发货接口。
	ruleID, err := fixture.store.Automation.Create(fixture.ctx, db.AutomationRuleInput{
		UserID: fixture.userID, CookieID: "cid", ItemID: "paid-item", Name: "付款发货", TriggerType: TriggerOrderPaid,
		Enabled: true, Priority: 100, ConfigJSON: `{}`,
		Actions: []db.AutomationActionInput{{ActionType: ActionSendCard, CardID: fixture.cardID, DeliveryCount: 1, Enabled: true, SortOrder: 1}, {ActionType: ActionConfirmShipment, Enabled: false, SortOrder: 2}},
	})
	if err != nil {
		t.Fatal(err)
	}
	// order 是待发货订单。
	order := seedManualRuleOrder(t, fixture, "manual-paid-order", time.Now().UTC(), time.Time{})
	order.ItemID = "paid-item"
	order.OrderStatus = "pending_ship"
	order.Quantity = "1"
	// rule 是待人工触发的规则。
	rule, err := fixture.store.Automation.Get(fixture.ctx, ruleID)
	if err != nil {
		t.Fatal(err)
	}
	// sender 记录人工触发实际发送的消息。
	sender := &testSender{}
	// center 使用真实运行协调器执行人工触发。
	center := New(fixture.store, testSenderProvider{sender: sender}, nil)
	// sent、runErr 保存人工触发结果。
	sent, runErr := center.ManualRuleTrigger(fixture.ctx, order, *rule)
	if runErr != nil || sent != 1 || len(sender.texts) != 1 {
		t.Fatalf("人工触发付款发货应发送一份卡密: sent=%d texts=%v err=%v", sent, sender.texts, runErr)
	}
}

// TestManualRuleTriggerRejectsUnsupportedAndDisabled 验证不支持的触发类型和停用规则都被拒绝。
func TestManualRuleTriggerRejectsUnsupportedAndDisabled(t *testing.T) {
	// fixture、cleanup 保存测试夹具与清理函数。
	fixture, cleanup := newManualRuleFixture(t)
	defer cleanup()
	// order 是人工触发的目标订单。
	order := seedManualRuleOrder(t, fixture, "manual-reject-order", time.Now().UTC(), time.Now().UTC())
	// center 只需要数据库依赖。
	center := New(fixture.store, nil, nil)
	// unsupported 是改价规则，不允许人工触发。
	unsupported := db.AutomationRule{ID: 1, UserID: fixture.userID, CookieID: "cid", TriggerType: TriggerOrderCreated, Enabled: true,
		Actions: []db.AutomationAction{{ActionType: ActionAdjustPrice, Enabled: true}}}
	// err 保存改价规则的人工触发拒绝错误。
	if _, err := center.ManualRuleTrigger(fixture.ctx, order, unsupported); !errors.Is(err, ErrManualRuleUnsupported) {
		t.Fatalf("改价规则不允许人工触发: %v", err)
	}
	// disabled 是停用的评价赠品规则。
	disabled := db.AutomationRule{ID: 2, UserID: fixture.userID, CookieID: "cid", TriggerType: TriggerBuyerReviewed, Enabled: false,
		Actions: []db.AutomationAction{{ActionType: ActionSendCard, CardID: fixture.cardID, DeliveryCount: 1, Enabled: true}}}
	// err 保存停用规则的人工触发拒绝错误。
	if _, err := center.ManualRuleTrigger(fixture.ctx, order, disabled); err == nil {
		t.Fatal("停用规则不允许人工触发")
	}
	// crossAccount 是其他账号的规则，必须拒绝。
	crossAccount := db.AutomationRule{ID: 3, UserID: fixture.userID, CookieID: "other-cid", TriggerType: TriggerBuyerReviewed, Enabled: true,
		Actions: []db.AutomationAction{{ActionType: ActionSendCard, CardID: fixture.cardID, DeliveryCount: 1, Enabled: true}}}
	// err 保存跨账号规则的人工触发拒绝错误。
	if _, err := center.ManualRuleTrigger(fixture.ctx, order, crossAccount); err == nil {
		t.Fatal("跨账号规则不允许人工触发")
	}
}

package automation

import (
	"context"
	"testing"
	"time"

	"xianyu-go/internal/db"
)

// TestReviewGiftWindowHours 验证评价赠品时间窗配置的解析与越界失败关闭。
func TestReviewGiftWindowHours(t *testing.T) {
	// cases 保存配置解析的关键分支：未配置、0、正常值、负数、超上限和非对象文本。
	cases := []struct {
		// name 是当前分支的测试名称。
		name string
		// config 是规则配置 JSON 文本。
		config string
		// wantHours 是期望解析出的小时数。
		wantHours int
		// wantValid 表示配置是否被判定为合法。
		wantValid bool
	}{
		{name: "未配置", config: "{}", wantHours: 0, wantValid: true},
		{name: "零表示不限制", config: `{"review_gift_max_hours":0}`, wantHours: 0, wantValid: true},
		{name: "正常小时", config: `{"review_gift_max_hours":72}`, wantHours: 72, wantValid: true},
		{name: "上限值", config: `{"review_gift_max_hours":8760}`, wantHours: 8760, wantValid: true},
		{name: "负数非法", config: `{"review_gift_max_hours":-1}`, wantHours: 0, wantValid: false},
		{name: "超过上限非法", config: `{"review_gift_max_hours":9000}`, wantHours: 0, wantValid: false},
		{name: "非对象配置按非法", config: "not-json", wantHours: 0, wantValid: false},
		{name: "非对象但含键按非法", config: `"review_gift_max_hours":5`, wantHours: 0, wantValid: false},
	}
	for /* testCase 是当前待验证的时间窗配置分支。 */ _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			// hours、valid 是当前配置的解析结果。
			hours, valid := reviewGiftWindowHours(testCase.config)
			if hours != testCase.wantHours || valid != testCase.wantValid {
				t.Fatalf("解析结果 hours=%d valid=%v 期望 %d/%v", hours, valid, testCase.wantHours, testCase.wantValid)
			}
		})
	}
}

// TestParseAutomationEventTime 验证生产写入的 RFC3339 时间和历史无时区文本都能解析。
func TestParseAutomationEventTime(t *testing.T) {
	// rfcTime 是生产写入格式的事件时间。
	rfcTime, rfcErr := parseAutomationEventTime("2026-03-01T08:00:00.123456789Z")
	if rfcErr != nil || !rfcTime.Equal(time.Date(2026, 3, 1, 8, 0, 0, 123456789, time.UTC)) {
		t.Fatalf("RFC3339Nano 解析错误 time=%v err=%v", rfcTime, rfcErr)
	}
	// legacyTime 是历史无时区文本，按 UTC 解释。
	legacyTime, legacyErr := parseAutomationEventTime("2026-03-01 08:00:00")
	if legacyErr != nil || !legacyTime.Equal(time.Date(2026, 3, 1, 8, 0, 0, 0, time.UTC)) {
		t.Fatalf("历史时间解析错误 time=%v err=%v", legacyTime, legacyErr)
	}
	// emptyErr 表示空时间文本的解析错误。
	if _, emptyErr := parseAutomationEventTime("  "); emptyErr == nil {
		t.Fatal("空时间必须解析失败")
	}
	// badErr 表示无法识别时间文本的解析错误。
	if _, badErr := parseAutomationEventTime("2026/03/01"); badErr == nil {
		t.Fatal("无法识别的时间必须解析失败")
	}
}

// TestReviewGiftWindowGate 验证付款到评价时间窗的放行、超时和无法验证分支。
func TestReviewGiftWindowGate(t *testing.T) {
	// store、cleanup 保存时间窗门禁测试使用的数据库和清理函数。
	store, cleanup := newAutomationTestStore(t)
	defer cleanup()
	// ctx 保存数据库与门禁共用的测试上下文。
	ctx := context.Background()
	// center 只使用数据库依赖，不注入发送器和日志。
	center := New(store, nil, nil)
	// base 是构造可控时间差的基准时间。
	base := time.Date(2026, 3, 1, 8, 0, 0, 0, time.UTC)
	// cases 保存门禁判定分支：窗口内、边界、超时、缺时间、时间倒挂和其他触发器。
	cases := []struct {
		// name 是当前分支的测试名称。
		name string
		// orderID 是订单标识；空值用于验证缺少订单号。
		orderID string
		// trigger 是任务触发类型。
		trigger string
		// config 是规则配置 JSON 文本。
		config string
		// paidAt 是写入订单的付款时间；零值表示不写。
		paidAt time.Time
		// reviewedAt 是写入订单的评价时间；零值表示不写。
		reviewedAt time.Time
		// createOrder 表示是否需要先创建订单事实。
		createOrder bool
		// wantBlocked 是期望的门禁结果。
		wantBlocked bool
	}{
		{name: "窗口内放行", orderID: "in-window", trigger: TriggerBuyerReviewed, config: `{"review_gift_max_hours":24}`, paidAt: base, reviewedAt: base.Add(2 * time.Hour), createOrder: true},
		{name: "恰好等于窗口放行", orderID: "edge", trigger: TriggerBuyerReviewed, config: `{"review_gift_max_hours":24}`, paidAt: base, reviewedAt: base.Add(24 * time.Hour), createOrder: true},
		{name: "超出窗口阻止", orderID: "late", trigger: TriggerBuyerReviewed, config: `{"review_gift_max_hours":24}`, paidAt: base, reviewedAt: base.Add(25 * time.Hour), createOrder: true, wantBlocked: true},
		{name: "未配置时间窗放行", orderID: "no-window", trigger: TriggerBuyerReviewed, config: `{}`, paidAt: base, reviewedAt: base.Add(500 * time.Hour), createOrder: true},
		{name: "零小时放行", orderID: "zero", trigger: TriggerBuyerReviewed, config: `{"review_gift_max_hours":0}`, paidAt: base, reviewedAt: base.Add(500 * time.Hour), createOrder: true},
		{name: "缺少付款时间阻止", orderID: "no-paid", trigger: TriggerBuyerReviewed, config: `{"review_gift_max_hours":24}`, reviewedAt: base, createOrder: true, wantBlocked: true},
		{name: "缺少评价时间阻止", orderID: "no-review", trigger: TriggerBuyerReviewed, config: `{"review_gift_max_hours":24}`, paidAt: base, createOrder: true, wantBlocked: true},
		{name: "评价早于付款阻止", orderID: "reversed", trigger: TriggerBuyerReviewed, config: `{"review_gift_max_hours":24}`, paidAt: base, reviewedAt: base.Add(-time.Hour), createOrder: true, wantBlocked: true},
		{name: "订单事实缺失阻止", orderID: "missing-order", trigger: TriggerBuyerReviewed, config: `{"review_gift_max_hours":24}`, paidAt: base, reviewedAt: base, createOrder: false, wantBlocked: true},
		{name: "缺少订单号阻止", orderID: "", trigger: TriggerBuyerReviewed, config: `{"review_gift_max_hours":24}`, createOrder: false, wantBlocked: true},
		{name: "付款发货忽略时间窗", orderID: "paid-trigger", trigger: TriggerOrderPaid, config: `{"review_gift_max_hours":24}`, paidAt: base, reviewedAt: base.Add(500 * time.Hour), createOrder: true},
		{name: "配置非法阻止", orderID: "invalid-config", trigger: TriggerBuyerReviewed, config: `{"review_gift_max_hours":9000}`, paidAt: base, reviewedAt: base, createOrder: true, wantBlocked: true},
	}
	for /* testCase 是当前待验证的时间窗门禁分支。 */ _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if testCase.createOrder {
				// err 保存测试订单事实创建错误。
				if err := store.Orders.Upsert(ctx, testCase.orderID, db.OrderUpsertOpts{CookieID: "cid"}); err != nil {
					t.Fatal(err)
				}
				// paidAt、reviewedAt 是写入订单的时间文本，零值写空串表示缺失。
				paidAt, reviewedAt := "", ""
				if !testCase.paidAt.IsZero() {
					paidAt = testCase.paidAt.Format(time.RFC3339Nano)
				}
				if !testCase.reviewedAt.IsZero() {
					reviewedAt = testCase.reviewedAt.Format(time.RFC3339Nano)
				}
				// err 保存测试订单时间事实写入错误。
				if _, err := store.DB.ExecContext(ctx, `UPDATE orders SET paid_at=?,buyer_reviewed_at=? WHERE order_id=?`, paidAt, reviewedAt, testCase.orderID); err != nil {
					t.Fatal(err)
				}
			}
			// task 是当前分支的评价赠品任务。
			task := Task{AccountID: "cid", TriggerType: testCase.trigger, OrderID: testCase.orderID, ItemID: "gift-item", ChatID: "chat", BuyerID: "buyer"}
			// rule 是当前分支使用的规则配置。
			rule := db.AutomationRule{ID: 3, TriggerType: TriggerBuyerReviewed, ConfigJSON: testCase.config}
			// decision、gateErr 是门禁判定结果与读取订单事实错误。
			decision, gateErr := center.reviewGiftWindowGate(ctx, task, rule)
			if gateErr != nil {
				t.Fatalf("门禁不应返回数据库错误: %v", gateErr)
			}
			if decision.Blocked != testCase.wantBlocked {
				t.Fatalf("门禁结果 blocked=%v 期望 %v，原因=%s", decision.Blocked, testCase.wantBlocked, decision.Reason)
			}
			if decision.Blocked && decision.Reason == "" {
				t.Fatal("阻止发送时必须给出审计原因")
			}
		})
	}
}

// TestExecuteRuleSkipsReviewGiftOutsideWindow 验证超出时间窗时不创建运行、不发送赠品，并写入跳过审计。
func TestExecuteRuleSkipsReviewGiftOutsideWindow(t *testing.T) {
	// store、cleanup 保存端到端门禁测试使用的数据库和清理函数。
	store, cleanup := newAutomationTestStore(t)
	defer cleanup()
	// ctx 保存数据库与自动化中心共用的测试上下文。
	ctx := context.Background()
	// admin 是规则和卡密组的所有者。
	admin, err := store.Users.GetByUsername(ctx, "admin")
	if err != nil {
		t.Fatal(err)
	}
	// cardID 是赠品文本卡密组。
	cardID, err := store.Cards.Create(ctx, &db.CardFull{Name: "赠品", Type: "text", TextContent: "赠品码", Enabled: true, UserID: admin.ID})
	if err != nil {
		t.Fatal(err)
	}
	// ruleID 是开启 24 小时时间窗的评价赠品规则。
	ruleID, err := store.Automation.Create(ctx, db.AutomationRuleInput{
		UserID: admin.ID, CookieID: "cid", ItemID: "gift-item", Name: "评价赠品时间窗", TriggerType: TriggerBuyerReviewed,
		Enabled: true, Priority: 100, ConfigJSON: `{"review_gift_max_hours":24}`,
		Actions: []db.AutomationActionInput{{ActionType: ActionSendCard, CardID: cardID, DeliveryCount: 1, Enabled: true, SortOrder: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	// base 是构造超时时间差的基准时间。
	base := time.Date(2026, 3, 1, 8, 0, 0, 0, time.UTC)
	// err 保存超时订单事实创建错误。
	if err := store.Orders.Upsert(ctx, "late-order", db.OrderUpsertOpts{CookieID: "cid", ItemID: "gift-item"}); err != nil {
		t.Fatal(err)
	}
	// err 保存订单时间事实写入错误。
	if _, err := store.DB.ExecContext(ctx, `UPDATE orders SET paid_at=?,buyer_reviewed_at=? WHERE order_id=?`,
		base.Format(time.RFC3339Nano), base.Add(48*time.Hour).Format(time.RFC3339Nano), "late-order"); err != nil {
		t.Fatal(err)
	}
	// sender 记录是否发生赠品发送。
	sender := &testSender{}
	// center 使用真实运行协调器执行规则，确保门禁位于生产路径上。
	center := New(store, testSenderProvider{sender: sender}, nil)
	// rule 是待执行的评价赠品规则。
	rule, err := store.Automation.Get(ctx, ruleID)
	if err != nil {
		t.Fatal(err)
	}
	// runErr 保存执行结果；超时属于正常跳过，不得报错。
	runErr := center.executeRule(ctx, Task{AccountID: "cid", TriggerType: TriggerBuyerReviewed, OrderID: "late-order",
		ItemID: "gift-item", ChatID: "chat", BuyerID: "buyer", Quantity: "1"}, *rule)
	if runErr != nil {
		t.Fatalf("超时跳过不应报错: %v", runErr)
	}
	if len(sender.texts) != 0 {
		t.Fatalf("超时订单不得发送赠品: %v", sender.texts)
	}
	// runs 是超时订单产生的自动化运行数量，必须为零。
	var runs int
	// err 保存运行数量查询错误。
	if err := store.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM automation_runs WHERE order_id='late-order'`).Scan(&runs); err != nil {
		t.Fatal(err)
	}
	if runs != 0 {
		t.Fatalf("超时订单不得创建自动化运行: runs=%d", runs)
	}
	// skipped 是跳过审计事件数量，必须至少一条并包含时间窗原因。
	var skipped int
	// err 保存跳过审计计数查询错误。
	if err := store.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM automation_audit_events WHERE order_id='late-order' AND status='skipped'`).Scan(&skipped); err != nil {
		t.Fatal(err)
	}
	if skipped == 0 {
		t.Fatal("超时跳过必须写入自动化审计")
	}
}

// TestExecuteRuleCancelsReviewGiftRunOutsideWindow 验证时间窗拦截已存在的运行时会收口为取消终态，
// 不会让它一直停留在 running 被恢复扫描反复重试。
func TestExecuteRuleCancelsReviewGiftRunOutsideWindow(t *testing.T) {
	// store、cleanup 保存运行收口测试使用的数据库和清理函数。
	store, cleanup := newAutomationTestStore(t)
	defer cleanup()
	// ctx 保存数据库与自动化中心共用的测试上下文。
	ctx := context.Background()
	// admin 是规则和卡密组的所有者。
	admin, err := store.Users.GetByUsername(ctx, "admin")
	if err != nil {
		t.Fatal(err)
	}
	// cardID 是赠品文本卡密组。
	cardID, err := store.Cards.Create(ctx, &db.CardFull{Name: "赠品", Type: "text", TextContent: "赠品码", Enabled: true, UserID: admin.ID})
	if err != nil {
		t.Fatal(err)
	}
	// ruleID 是开启 24 小时时间窗的评价赠品规则。
	ruleID, err := store.Automation.Create(ctx, db.AutomationRuleInput{
		UserID: admin.ID, CookieID: "cid", ItemID: "gift-item", Name: "评价赠品时间窗", TriggerType: TriggerBuyerReviewed,
		Enabled: true, Priority: 100, ConfigJSON: `{"review_gift_max_hours":24}`,
		Actions: []db.AutomationActionInput{{ActionType: ActionSendCard, CardID: cardID, DeliveryCount: 1, Enabled: true, SortOrder: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	// base 是构造超时时间差的基准时间。
	base := time.Date(2026, 3, 1, 8, 0, 0, 0, time.UTC)
	// err 保存超时订单事实创建错误。
	if err := store.Orders.Upsert(ctx, "late-run-order", db.OrderUpsertOpts{CookieID: "cid", ItemID: "gift-item"}); err != nil {
		t.Fatal(err)
	}
	// err 保存超时订单时间事实写入错误。
	if _, err := store.DB.ExecContext(ctx, `UPDATE orders SET paid_at=?,buyer_reviewed_at=? WHERE order_id=?`,
		base.Format(time.RFC3339Nano), base.Add(48*time.Hour).Format(time.RFC3339Nano), "late-run-order"); err != nil {
		t.Fatal(err)
	}
	// runID、started 是被延迟动作持有的既有运行标识与领取结果。
	runID, started, err := store.Automation.TryStartRun(ctx, db.AutomationRun{RuleID: ruleID, CookieID: "cid", ItemID: "gift-item",
		OrderID: "late-run-order", TriggerType: TriggerBuyerReviewed, TriggerKey: "late-run-key",
		LeaseExpiresAt: time.Now().Add(time.Minute).Unix()})
	if err != nil || !started {
		t.Fatalf("创建既有运行失败 start=%v err=%v", started, err)
	}
	// rule 是待执行的评价赠品规则。
	rule, err := store.Automation.Get(ctx, ruleID)
	if err != nil {
		t.Fatal(err)
	}
	// sender 记录是否发生赠品发送。
	sender := &testSender{}
	// center 使用真实运行协调器执行规则。
	center := New(store, testSenderProvider{sender: sender}, nil)
	// task 携带既有运行标识，模拟延迟动作到期后的继续执行。
	task := Task{AccountID: "cid", TriggerType: TriggerBuyerReviewed, OrderID: "late-run-order", ItemID: "gift-item",
		ChatID: "chat", BuyerID: "buyer", Quantity: "1", Raw: map[string]any{"automation_run_id": runID}}
	// runErr 保存时间窗拦截的执行结果。
	if runErr := center.executeRule(ctx, task, *rule); runErr != nil {
		t.Fatalf("时间窗拦截不应报错: %v", runErr)
	}
	if len(sender.texts) != 0 {
		t.Fatalf("超时订单不得发送赠品: %v", sender.texts)
	}
	// run、runErr 保存收口后的运行快照。
	run, runErr := store.Automation.GetRun(ctx, runID)
	if runErr != nil {
		t.Fatal(runErr)
	}
	if run.Status != "canceled" {
		t.Fatalf("超出时间窗的既有运行必须收口为取消终态: status=%s", run.Status)
	}
}

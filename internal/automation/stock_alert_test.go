package automation

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"xianyu-go/internal/db"
)

// stockAlertCall 保存一次库存告急通知调用的参数快照，用于断言卡密组、剩余数量、阈值和幂等键。
type stockAlertCall struct {
	// AccountID 是触发发货的账号标识。
	AccountID string
	// CardID 是告急卡密组标识。
	CardID int64
	// CardName 是告急卡密组名称。
	CardName string
	// Remaining 是剩余可用卡密行数。
	Remaining int64
	// Threshold 是卡密组配置的告急阈值。
	Threshold int64
	// IdempotencyKey 是本次告急的稳定幂等键。
	IdempotencyKey string
}

// stockAlertProbe 记录自动化终态与库存告急通知调用，供自动化层接线测试断言。
type stockAlertProbe struct {
	// stockCalls 保存每次库存告急通知的参数快照。
	stockCalls []stockAlertCall
	// runCalls 保存回退到旧统一入口的自动化终态通知次数。
	runCalls int
}

// NotifyAutomationRun 记录旧统一入口的自动化终态通知调用次数。
func (p *stockAlertProbe) NotifyAutomationRun(context.Context, int64, string, string, string, string, string, string) {
	p.runCalls++
}

// NotifyStockLow 记录一次库存告急通知调用及其全部参数。
func (p *stockAlertProbe) NotifyStockLow(_ context.Context, accountID string, cardID int64, cardName string, remaining, threshold int64, idempotencyKey string) {
	p.stockCalls = append(p.stockCalls, stockAlertCall{AccountID: accountID, CardID: cardID, CardName: cardName, Remaining: remaining, Threshold: threshold, IdempotencyKey: idempotencyKey})
}

// detailedNotifyProbe 记录带补充展示字段的自动化终态通知与事务内 outbox 计算调用。
type detailedNotifyProbe struct {
	// fields 保存最近一次通知调用收到的补充展示字段。
	fields map[string]string
	// status 保存最近一次通知调用收到的终态。
	status string
	// message 保存最近一次通知调用收到的通知正文。
	message string
	// calls 保存带补充字段通知的调用次数。
	calls int
	// prepareCalls 保存带补充字段 outbox 计算的调用次数。
	prepareCalls int
}

// NotifyAutomationRun 记录旧统一入口调用，带补充字段入口应优先命中。
func (p *detailedNotifyProbe) NotifyAutomationRun(context.Context, int64, string, string, string, string, string, string) {
	p.calls += 100
}

// NotifyAutomationRunForTriggerDetail 记录带补充字段的触发类别通知调用。
func (p *detailedNotifyProbe) NotifyAutomationRunForTriggerDetail(_ context.Context, _ string, _ int64, _, _, _ string, status, message, _ string, fields map[string]string) {
	p.calls++
	p.status = status
	p.message = message
	p.fields = fields
}

// PrepareAutomationRunOutboxDetail 记录带补充字段的事务内 outbox 计算调用并返回一条固定记录。
func (p *detailedNotifyProbe) PrepareAutomationRunOutboxDetail(_ context.Context, _ string, runID int64, _, _, _ string, _ string, _ string, _ string, fields map[string]string) ([]db.NotificationOutboxInput, error) {
	p.prepareCalls++
	p.fields = fields
	return []db.NotificationOutboxInput{{ChannelID: 1, EventType: "manual_intervention_required", Body: "body", IdempotencyKey: "automation-run:" + itoa(runID) + ":needs_review"}}, nil
}

// TestAutomationPlanCardIDsCollectsDeduplicatedCards 验证动作计划只收集发送卡密与模板绑定引用的卡密组并去重保序。
func TestAutomationPlanCardIDsCollectsDeduplicatedCards(t *testing.T) {
	// plan 保存覆盖发送卡密、发送模板、重复引用和无关动作的冻结动作计划。
	plan := []db.AutomationAction{
		{ActionType: ActionSendCard, CardID: 5},
		{ActionType: ActionSendTemplate, TemplateBindings: []db.DeliveryTemplateBinding{{VariableKey: "a", CardID: 6}, {VariableKey: "b", CardID: 7}, {VariableKey: "c", CardID: 0}}},
		{ActionType: ActionSendCard, CardID: 5},
		{ActionType: ActionConfirmShipment, CardID: 9},
		{ActionType: ActionSendCard, CardID: 0},
		{ActionType: ActionSendTemplate, TemplateBindings: []db.DeliveryTemplateBinding{{VariableKey: "d", CardID: 6}}},
	}
	// ids 保存收集到的卡密组标识。
	ids := automationPlanCardIDs(plan)
	if len(ids) != 3 || ids[0] != 5 || ids[1] != 6 || ids[2] != 7 {
		t.Fatalf("卡密组收集结果异常: %v", ids)
	}
}

// TestNotificationFieldHelpers 验证规格文本、时间格式化和空值处理分支。
func TestNotificationFieldHelpers(t *testing.T) {
	// specCases 保存规格展示样例。
	specCases := []struct {
		// name 是子用例说明。
		name string
		// specName、specValue 是规格名与规格值。
		specName, specValue string
		// want 是期望的规格展示文本。
		want string
	}{
		{name: "名称与值", specName: " 套餐 ", specValue: " 标准 ", want: "套餐：标准"},
		{name: "仅值", specName: " ", specValue: "标准", want: "标准"},
		{name: "仅名称", specName: "套餐", specValue: "", want: "套餐"},
		{name: "都为空", specName: " ", specValue: " ", want: ""},
	}
	// testCase 是当前遍历的规格样例，包含规格名、规格值与期望展示文本。
	for _, testCase := range specCases {
		// got 保存当前样例组合出的规格展示文本，用于与期望值比对。
		if got := notificationSpecLabel(Task{SpecName: testCase.specName, SpecValue: testCase.specValue}); got != testCase.want {
			t.Fatalf("%s: got=%q want=%q", testCase.name, got, testCase.want)
		}
	}
	// got 保存空时间文本经格式化后返回的结果，应为空串。
	if got := formatNotificationTime("  "); got != "" {
		t.Fatalf("空时间应返回空串，got=%q", got)
	}
	// parsed 保存用于计算期望本地展示文本的基准时间。
	parsed, parseErr := time.Parse(time.RFC3339Nano, "2026-10-10T02:03:04Z")
	if parseErr != nil {
		t.Fatalf("解析基准时间失败: %v", parseErr)
	}
	// got 保存 RFC3339 时间文本转换后的本地展示文本，应与基准时间按本地时区格式化结果一致。
	if got := formatNotificationTime("2026-10-10T02:03:04Z"); got != parsed.Local().Format("2006-01-02 15:04:05") {
		t.Fatalf("RFC3339 时间应转换为本地时间，got=%q", got)
	}
	// got 保存非 RFC3339 历史时间文本去空白后的原样返回值。
	if got := formatNotificationTime(" 2026-10-09 08:00:00 "); got != "2026-10-09 08:00:00" {
		t.Fatalf("非 RFC3339 历史文本应原样去空白返回，got=%q", got)
	}
}

// TestRunNotificationFieldsCollectsOrderItemBuyerAndTime 验证补充通知字段包含买家昵称、订单号、商品标题、规格、数量、金额和对应时间。
func TestRunNotificationFieldsCollectsOrderItemBuyerAndTime(t *testing.T) {
	// store、cleanup 保存自动化测试 Store 及关闭函数。
	store, cleanup := newAutomationTestStore(t)
	defer cleanup()
	// ctx 保存字段查询使用的取消上下文。
	ctx := context.Background()
	// err 保存写入商品标题测试数据的数据库错误。
	if _, err := store.DB.ExecContext(ctx, `INSERT INTO item_info (cookie_id,item_id,item_title) VALUES ('cid','item-1','测试商品')`); err != nil {
		t.Fatalf("写入商品标题失败: %v", err)
	}
	// err 保存写入订单事实测试数据的数据库错误。
	if err := store.Orders.Upsert(ctx, "order-1", db.OrderUpsertOpts{CookieID: "cid", ItemID: "item-1", BuyerID: "buyer-1", CreatedAt: "2026-10-09 08:00:00"}); err != nil {
		t.Fatalf("写入订单事实失败: %v", err)
	}
	// err 保存标记订单付款时间事件的数据库错误。
	if err := store.Automation.MarkOrderEventTime(ctx, "order-1", "paid_at"); err != nil {
		t.Fatalf("写入付款时间失败: %v", err)
	}
	// center 保存只用于通知字段查询的自动化中心。
	center := NewWithDependencies(store, testSenderProvider{sender: &testSender{}}, nil, CenterDependencies{})
	// task 是带买家昵称、规格、数量和金额的付款发货任务。
	task := Task{AccountID: "cid", OrderID: "order-1", ItemID: "item-1", BuyerID: "buyer-1", BuyerNickname: "小明", SpecName: "套餐", SpecValue: "标准", Quantity: "2", Amount: "19.90", TriggerType: TriggerOrderPaid}
	// fields 保存汇总后的补充展示字段。
	fields := center.runNotificationFields(ctx, task)
	// key 是期望展示字段的中文标签；want 是该标签对应的期望展示值。
	for key, want := range map[string]string{
		"订单号": "order-1", "买家": "小明 (ID: buyer-1)", "商品": "测试商品 (ID: item-1)",
		"规格": "套餐：标准", "数量": "2", "金额": "19.90",
	} {
		if fields[key] != want {
			t.Fatalf("字段 %s=%q want %q，fields=%v", key, fields[key], want, fields)
		}
	}
	if strings.TrimSpace(fields["付款时间"]) == "" {
		t.Fatalf("付款发货应带付款时间字段: %v", fields)
	}
	// 评价赠品任务取评价时间字段。
	if err := store.Automation.MarkOrderEventTime(ctx, "order-1", "buyer_reviewed_at"); err != nil {
		t.Fatalf("写入评价时间失败: %v", err)
	}
	// reviewFields 保存评价赠品任务汇总出的补充展示字段，用于验证取评价时间。
	reviewFields := center.runNotificationFields(ctx, Task{AccountID: "cid", OrderID: "order-1", ItemID: "item-1", TriggerType: TriggerBuyerReviewed})
	if strings.TrimSpace(reviewFields["评价时间"]) == "" {
		t.Fatalf("评价赠品应带评价时间字段: %v", reviewFields)
	}
	// 其他触发类型取订单创建时间字段。
	createdFields := center.runNotificationFields(ctx, Task{AccountID: "cid", OrderID: "order-1", ItemID: "item-1", TriggerType: TriggerOrderCreated})
	// expectedCreated 是订单创建时间（UTC 08:00）按本地时区格式化后的展示值。
	expectedCreated := formatNotificationTime("2026-10-09T08:00:00Z")
	if createdFields["订单时间"] != expectedCreated {
		t.Fatalf("订单创建时间字段异常: %v want=%q", createdFields, expectedCreated)
	}
	// 无买家昵称、无规格、无商品标识且订单缺失时只返回可确定字段。
	minimalFields := center.runNotificationFields(ctx, Task{AccountID: "cid", BuyerID: "buyer-2", OrderID: "missing-order"})
	if minimalFields["订单号"] != "missing-order" {
		t.Fatalf("缺少订单事实时仍应保留订单号: %v", minimalFields)
	}
	// exists 表示汇总字段中是否存在商品字段；缺少商品标题时不应存在。
	if _, exists := minimalFields["商品"]; exists {
		t.Fatalf("缺少商品标题时不应输出商品字段: %v", minimalFields)
	}
	// exists 表示汇总字段中是否存在付款时间字段；订单事实缺失时不应存在。
	if _, exists := minimalFields["付款时间"]; exists {
		t.Fatalf("订单缺失时不应输出时间字段: %v", minimalFields)
	}
	// 只有买家昵称没有买家ID时只展示昵称。
	nameOnly := center.runNotificationFields(ctx, Task{AccountID: "cid", BuyerNickname: "只有昵称"})
	if nameOnly["买家"] != "只有昵称" {
		t.Fatalf("仅昵称时买家字段异常: %v", nameOnly)
	}
	// 没有 Store 的中心仍能返回任务自带的展示字段。
	emptyCenter := &Center{}
	// got 保存无 Store 中心仅凭任务自带信息汇总出的展示字段。
	if got := emptyCenter.runNotificationFields(ctx, Task{OrderID: "o2", Quantity: "1"}); got["订单号"] != "o2" || got["数量"] != "1" {
		t.Fatalf("空中心字段汇总异常: %v", got)
	}
}

// TestNotifyStockAlertsAlertsOncePerEpisode 验证发货成功后的库存评估只在跌破阈值时通知一次，补货后再次跌破产生新告警。
func TestNotifyStockAlertsAlertsOncePerEpisode(t *testing.T) {
	// store、cleanup 保存自动化测试 Store 及关闭函数。
	store, cleanup := newAutomationTestStore(t)
	defer cleanup()
	// ctx 保存评估与库存更新使用的取消上下文。
	ctx := context.Background()
	// admin、adminErr 保存卡密组所属用户。
	admin, adminErr := store.Users.GetByUsername(ctx, "admin")
	if adminErr != nil {
		t.Fatalf("读取测试用户失败: %v", adminErr)
	}
	// cardID、cardErr 保存三条库存、阈值 2 的数据卡密组创建结果。
	cardID, cardErr := store.Cards.Create(ctx, &db.CardFull{Name: "告急组", Type: "data", DataContent: "K1\nK2\nK3", Enabled: true, UserID: admin.ID, StockAlertThreshold: 2})
	if cardErr != nil {
		t.Fatalf("创建卡密组失败: %v", cardErr)
	}
	// probe 记录库存告急通知调用。
	probe := &stockAlertProbe{}
	// center 保存注入库存告急通知探针的自动化中心。
	center := NewWithDependencies(store, testSenderProvider{sender: &testSender{}}, nil, CenterDependencies{Notifier: probe})
	// task 是引用该卡密组的付款发货任务。
	task := Task{AccountID: "cid", TriggerType: TriggerOrderPaid, ActionPlan: []db.AutomationAction{{ActionType: ActionSendCard, CardID: cardID}}}
	center.notifyStockAlerts(ctx, task)
	if len(probe.stockCalls) != 0 {
		t.Fatalf("库存充足时不应发送告急通知: %+v", probe.stockCalls)
	}
	// err 保存把卡密库存消耗为一条的数据库更新错误。
	if _, err := store.DB.ExecContext(ctx, `UPDATE cards SET data_content=? WHERE id=?`, "K1", cardID); err != nil {
		t.Fatalf("消耗库存失败: %v", err)
	}
	center.notifyStockAlerts(ctx, task)
	center.notifyStockAlerts(ctx, task)
	if len(probe.stockCalls) != 1 {
		t.Fatalf("同一轮告急只应通知一次: %+v", probe.stockCalls)
	}
	// call 是首次告急通知的参数快照。
	call := probe.stockCalls[0]
	if call.AccountID != "cid" || call.CardID != cardID || call.CardName != "告急组" || call.Remaining != 1 || call.Threshold != 2 || call.IdempotencyKey != "card-stock-alert:"+itoa(cardID)+":1" {
		t.Fatalf("首次告急通知参数异常: %+v", call)
	}
	// err 保存把卡密库存补回三条的数据库更新错误。
	if _, err := store.DB.ExecContext(ctx, `UPDATE cards SET data_content=? WHERE id=?`, "K1\nK2\nK3", cardID); err != nil {
		t.Fatalf("补货失败: %v", err)
	}
	center.notifyStockAlerts(ctx, task)
	if len(probe.stockCalls) != 1 {
		t.Fatalf("补货后重新武装不应产生通知: %+v", probe.stockCalls)
	}
	// err 保存再次把卡密库存清空的数据库更新错误。
	if _, err := store.DB.ExecContext(ctx, `UPDATE cards SET data_content=? WHERE id=?`, "", cardID); err != nil {
		t.Fatalf("再次耗尽库存失败: %v", err)
	}
	center.notifyStockAlerts(ctx, task)
	if len(probe.stockCalls) != 2 || probe.stockCalls[1].IdempotencyKey != "card-stock-alert:"+itoa(cardID)+":2" || probe.stockCalls[1].Remaining != 0 {
		t.Fatalf("再次跌破阈值应产生新告警: %+v", probe.stockCalls)
	}
	// 模板绑定引用的卡密组同样参与评估，不存在的卡密组只记录警告。
	templateCardID, templateErr := store.Cards.Create(ctx, &db.CardFull{Name: "模板组", Type: "data", DataContent: "T1", Enabled: true, UserID: admin.ID, StockAlertThreshold: 5})
	if templateErr != nil {
		t.Fatalf("创建模板卡密组失败: %v", templateErr)
	}
	// templateTask 是模板动作绑定两个卡密组（其一不存在）的付款发货任务，用于验证模板变量绑定的库存评估。
	templateTask := Task{AccountID: "cid", TriggerType: TriggerOrderPaid, ActionPlan: []db.AutomationAction{
		{ActionType: ActionSendTemplate, TemplateBindings: []db.DeliveryTemplateBinding{{VariableKey: "v", CardID: templateCardID}, {VariableKey: "x", CardID: 999999}}},
	}}
	center.notifyStockAlerts(ctx, templateTask)
	if len(probe.stockCalls) != 3 || probe.stockCalls[2].CardID != templateCardID || probe.stockCalls[2].Remaining != 1 || probe.stockCalls[2].Threshold != 5 {
		t.Fatalf("模板绑定卡密组告急通知异常: %+v", probe.stockCalls)
	}
	// 没有库存告急能力的通知器与空通知器都不应 panic。
	legacy := NewWithDependencies(store, testSenderProvider{sender: &testSender{}}, nil, CenterDependencies{Notifier: &legacyNotifierOnly{}})
	legacy.notifyStockAlerts(ctx, templateTask)
	NewWithDependencies(store, testSenderProvider{sender: &testSender{}}, nil, CenterDependencies{}).notifyStockAlerts(ctx, templateTask)
	// 空中心与空上下文安全返回。
	var nilCenter *Center
	nilCenter.notifyStockAlerts(ctx, task)
	center.notifyStockAlerts(nil, task)
}

// legacyNotifierOnly 只实现旧自动化通知能力，用于验证库存告急能力缺失时的兼容跳过。
type legacyNotifierOnly struct{}

// NotifyAutomationRun 记录旧自动化终态通知调用，不提供库存告急能力。
func (l *legacyNotifierOnly) NotifyAutomationRun(context.Context, int64, string, string, string, string, string, string) {
}

// TestDeliveryNotifierPrefersDetailedFields 验证终态通知优先使用带补充字段的能力，并覆盖成功、人工核对与旧替身回退路径。
func TestDeliveryNotifierPrefersDetailedFields(t *testing.T) {
	// detailed 记录带补充字段的通知调用。
	detailed := &detailedNotifyProbe{}
	// notifier 保存注入补充字段回调的通知适配器。
	notifier := deliveryNotifier{
		current: func() Notifier { return detailed },
		details: func(context.Context, Task) map[string]string {
			return map[string]string{"订单号": "order-9", "买家": "小明 (ID: buyer-9)"}
		},
	}
	// task 是带买家与规格的付款发货任务。
	task := Task{AccountID: "cid", OrderID: "order-9", ItemID: "item-9", BuyerID: "buyer-9", BuyerNickname: "小明", TriggerType: TriggerOrderPaid}
	notifier.notifyResult(context.Background(), task, 301, "success", 1, "")
	if detailed.calls != 1 || detailed.status != "success" || detailed.fields["订单号"] != "order-9" || !strings.Contains(detailed.message, "付款发货成功") {
		t.Fatalf("成功通知未使用补充字段能力: calls=%d status=%q fields=%v message=%q", detailed.calls, detailed.status, detailed.fields, detailed.message)
	}
	notifier.notifyResult(context.Background(), task, 301, "needs_review", 1, "订单状态不确定")
	if detailed.calls != 2 || detailed.status != "needs_review" || !strings.Contains(detailed.message, "需要人工处理") {
		t.Fatalf("人工核对通知未使用补充字段能力: calls=%d status=%q message=%q", detailed.calls, detailed.status, detailed.message)
	}
	notifier.notifyResult(context.Background(), task, 301, "canceled", 0, "")
	if detailed.calls != 2 {
		t.Fatalf("取消状态不应发送通知: calls=%d", detailed.calls)
	}
	// legacy 记录回退到旧统一入口的调用。
	legacy := &stockAlertProbe{}
	// legacyAdapter 保存注入旧通知器的通知适配器，用于验证回退到统一入口的兼容路径。
	legacyAdapter := deliveryNotifier{current: func() Notifier { return legacy }}
	legacyAdapter.notifyResult(context.Background(), task, 302, "success", 1, "")
	if legacy.runCalls != 1 {
		t.Fatalf("旧通知器应回退到统一入口: runCalls=%d", legacy.runCalls)
	}
	// 通知器未注入时直接返回。
	missing := deliveryNotifier{current: func() Notifier { return nil }}
	missing.notifyResult(context.Background(), task, 303, "success", 1, "")
}

// TestTaskFromRunSnapshotRecoversDetailFields 验证运行快照可恢复买家昵称、规格、数量与金额，并容忍空快照或损坏快照。
func TestTaskFromRunSnapshotRecoversDetailFields(t *testing.T) {
	// snapshot 保存待编码为运行原始事件的非敏感任务快照。
	snapshot := Task{BuyerNickname: "小明", SpecName: "套餐", SpecValue: "标准", Quantity: "2", Amount: "19.90"}
	// raw、marshalErr 保存任务快照 JSON 及编码错误。
	raw, marshalErr := json.Marshal(snapshot)
	if marshalErr != nil {
		t.Fatalf("编码任务快照失败: %v", marshalErr)
	}
	// run 保存带任务快照的运行记录，运行记录自身字段优先。
	run := db.AutomationRun{CookieID: "cid", BuyerID: "buyer-1", ItemID: "item-1", ChatID: "chat-1", OrderID: "order-1", TriggerType: TriggerOrderPaid, RawEventJSON: string(raw)}
	// task 保存恢复后的任务上下文。
	task := taskFromRunSnapshot(run)
	if task.AccountID != "cid" || task.BuyerID != "buyer-1" || task.BuyerNickname != "小明" || task.SpecName != "套餐" || task.SpecValue != "标准" || task.Quantity != "2" || task.Amount != "19.90" {
		t.Fatalf("运行快照恢复字段异常: %+v", task)
	}
	// 空快照与损坏快照只返回运行记录中的最小上下文。
	emptyTask := taskFromRunSnapshot(db.AutomationRun{CookieID: "cid", OrderID: "order-2", RawEventJSON: ""})
	if emptyTask.AccountID != "cid" || emptyTask.OrderID != "order-2" || emptyTask.BuyerNickname != "" {
		t.Fatalf("空快照恢复异常: %+v", emptyTask)
	}
	// brokenTask 保存损坏快照恢复出的任务上下文，应只保留运行记录中的最小字段。
	brokenTask := taskFromRunSnapshot(db.AutomationRun{CookieID: "cid", RawEventJSON: "{坏"})
	if brokenTask.AccountID != "cid" || brokenTask.Quantity != "" {
		t.Fatalf("损坏快照恢复异常: %+v", brokenTask)
	}
}

// TestPrepareRunNeedsReviewOutboxUsesDetailedPreparer 验证人工核对 outbox 计算优先使用带补充字段的准备能力，并保留旧准备能力与缺失通知器的兼容分支。
func TestPrepareRunNeedsReviewOutboxUsesDetailedPreparer(t *testing.T) {
	// detailed 记录带补充字段的 outbox 计算调用。
	detailed := &detailedNotifyProbe{}
	// run 保存带任务快照的运行记录。
	run := db.AutomationRun{ID: 401, CookieID: "cid", OrderID: "order-4", TriggerType: TriggerOrderPaid, RawEventJSON: `{"BuyerNickname":"小明"}`}
	// adapter 保存注入带补充字段准备能力通知器的通知适配器。
	adapter := deliveryNotifier{
		current: func() Notifier { return detailed },
		details: func(context.Context, Task) map[string]string {
			return map[string]string{"买家": "小明 (ID: buyer-4)"}
		},
	}
	// messages、supported、err 保存事务内 outbox 计算结果。
	messages, supported, err := adapter.prepareRunNeedsReviewOutbox(context.Background(), run, "原因")
	if err != nil || !supported || detailed.prepareCalls != 1 || len(messages) != 1 {
		t.Fatalf("带补充字段准备能力未被使用: supported=%v calls=%d messages=%d err=%v", supported, detailed.prepareCalls, len(messages), err)
	}
	if detailed.fields["买家"] != "小明 (ID: buyer-4)" {
		t.Fatalf("人工核对准备未携带补充字段: %v", detailed.fields)
	}
	// legacyPreparer 只实现旧事务内 outbox 计算能力。
	legacyPreparer := &outboxPrepareOnly{}
	// legacyAdapter 保存注入旧准备能力通知器的通知适配器，用于验证兼容回退路径。
	legacyAdapter := deliveryNotifier{current: func() Notifier { return legacyPreparer }}
	// legacyMessages、legacySupported、legacyErr 保存旧准备能力计算的 outbox 记录、是否支持事务内入队及计算错误。
	legacyMessages, legacySupported, legacyErr := legacyAdapter.prepareRunNeedsReviewOutbox(context.Background(), run, "原因")
	if legacyErr != nil || !legacySupported || legacyPreparer.calls != 1 || len(legacyMessages) != 1 {
		t.Fatalf("旧事务内准备能力未被使用: supported=%v calls=%d messages=%d err=%v", legacySupported, legacyPreparer.calls, len(legacyMessages), legacyErr)
	}
	// 不支持事务内入队的通知器返回 supported=false。
	unsupported := deliveryNotifier{current: func() Notifier { return &legacyNotifierOnly{} }}
	// ok、prepareErr 保存是否支持事务内入队及计算错误；不支持的通知器应返回 ok=false 且无错误。
	if _, ok, prepareErr := unsupported.prepareRunNeedsReviewOutbox(context.Background(), run, "原因"); ok || prepareErr != nil {
		t.Fatalf("不支持事务内入队的通知器应返回 supported=false: ok=%v err=%v", ok, prepareErr)
	}
	// 通知器未注入时返回 supported=false。
	missing := deliveryNotifier{current: func() Notifier { return nil }}
	// ok、prepareErr 保存是否支持事务内入队及计算错误；通知器缺失时同样应返回 ok=false 且无错误。
	if _, ok, prepareErr := missing.prepareRunNeedsReviewOutbox(context.Background(), run, "原因"); ok || prepareErr != nil {
		t.Fatalf("未注入通知器应返回 supported=false: ok=%v err=%v", ok, prepareErr)
	}
}

// outboxPrepareOnly 只实现旧事务内 outbox 计算能力，用于验证兼容回退路径。
type outboxPrepareOnly struct {
	// calls 保存旧事务内准备入口的调用次数。
	calls int
}

// NotifyAutomationRun 记录旧自动化终态通知调用。
func (o *outboxPrepareOnly) NotifyAutomationRun(context.Context, int64, string, string, string, string, string, string) {
}

// PrepareAutomationRunOutbox 返回一条固定的人工核对 outbox 记录。
func (o *outboxPrepareOnly) PrepareAutomationRunOutbox(_ context.Context, _ string, runID int64, _, _, _ string, _ string, _ string, _ string) ([]db.NotificationOutboxInput, error) {
	o.calls++
	return []db.NotificationOutboxInput{{ChannelID: 1, EventType: "manual_intervention_required", Body: "body", IdempotencyKey: "automation-run:" + itoa(runID) + ":needs_review"}}, nil
}

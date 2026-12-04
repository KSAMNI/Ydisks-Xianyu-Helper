package automation

import (
	"context"
	"testing"

	"xianyu-go/internal/db"
)

// TestDeliverySendCountSingleGiftPerOrder 验证多件只发一份只作用于评价赠品，其他触发类型仍按购买件数发送。
func TestDeliverySendCountSingleGiftPerOrder(t *testing.T) {
	// cases 保存发货倍数计算的关键分支：开关开启、其他触发类型以及份数或件数缺失。
	cases := []struct {
		// name 是当前分支的测试名称。
		name string
		// task 是携带触发类型与购买件数的自动化任务。
		task Task
		// action 是带每件份数与赠品开关的动作配置。
		action db.AutomationAction
		// want 是期望的实际发送数量。
		want int
	}{
		{name: "评价赠品多件只发一份", task: Task{TriggerType: TriggerBuyerReviewed, Quantity: "3"}, action: db.AutomationAction{DeliveryCount: 1, SingleGiftPerOrder: true}, want: 1},
		{name: "评价赠品每单两份", task: Task{TriggerType: TriggerBuyerReviewed, Quantity: "3"}, action: db.AutomationAction{DeliveryCount: 2, SingleGiftPerOrder: true}, want: 2},
		{name: "开关关闭仍按件数", task: Task{TriggerType: TriggerBuyerReviewed, Quantity: "3"}, action: db.AutomationAction{DeliveryCount: 1}, want: 3},
		{name: "付款发货忽略赠品开关", task: Task{TriggerType: TriggerOrderPaid, Quantity: "3"}, action: db.AutomationAction{DeliveryCount: 1, SingleGiftPerOrder: true}, want: 3},
		{name: "件数缺失按一件", task: Task{TriggerType: TriggerBuyerReviewed}, action: db.AutomationAction{DeliveryCount: 2}, want: 2},
		{name: "份数缺失按一份", task: Task{TriggerType: TriggerBuyerReviewed, Quantity: "4"}, action: db.AutomationAction{SingleGiftPerOrder: true}, want: 1},
	}
	for /* testCase 是当前待验证的发送数量分支。 */ _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			// got 是当前分支计算出的实际发送数量。
			if got := deliverySendCount(testCase.task, testCase.action); got != testCase.want {
				t.Fatalf("发送数量=%d 期望 %d", got, testCase.want)
			}
		})
	}
}

// TestSendCardSingleGiftPerOrderSendsOnce 验证评价赠品开启多件只发一份后，多件订单只发送一条赠品消息。
func TestSendCardSingleGiftPerOrderSendsOnce(t *testing.T) {
	// store、cleanup 保存赠品发送测试使用的数据库和清理函数。
	store, cleanup := newAutomationTestStore(t)
	defer cleanup()
	// ctx 保存数据库与执行器共用的测试上下文。
	ctx := context.Background()
	// admin 保存创建测试卡密组所需的用户。
	admin, err := store.Users.GetByUsername(ctx, "admin")
	if err != nil {
		t.Fatal(err)
	}
	// cardID 保存赠品文本卡密组标识。
	cardID, err := store.Cards.Create(ctx, &db.CardFull{Name: "赠品", Type: "text", TextContent: "赠品码", Enabled: true, UserID: admin.ID})
	if err != nil {
		t.Fatal(err)
	}
	// sender 保存赠品实际发出的买家消息。
	sender := &testSender{}
	// executor 是注入测试数据库和消息发送器的动作执行器。
	executor := automationActionExecutor{store: store, senders: testSenderProvider{sender: sender}}
	// sent、sendErr 保存赠品发送数量和发送错误。
	sent, sendErr := executor.sendCard(ctx, Task{AccountID: "cid", OrderID: "order", ChatID: "chat", BuyerID: "buyer", Quantity: "3", TriggerType: TriggerBuyerReviewed},
		db.AutomationAction{ActionType: ActionSendCard, CardID: cardID, DeliveryCount: 1, SingleGiftPerOrder: true, ConfigJSON: `{}`})
	if sendErr != nil || sent != 1 || len(sender.texts) != 1 {
		t.Fatalf("评价赠品多件应只发一份 sent=%d texts=%v err=%v", sent, sender.texts, sendErr)
	}
}

// TestSendTemplateSingleGiftPerOrderKeepsOneUnit 验证发货模板在评价赠品多件只发一份时只取一份卡密变量。
func TestSendTemplateSingleGiftPerOrderKeepsOneUnit(t *testing.T) {
	// store、cleanup 保存模板赠品测试使用的数据库和清理函数。
	store, cleanup := newAutomationTestStore(t)
	defer cleanup()
	// ctx 保存数据库与执行器共用的测试上下文。
	ctx := context.Background()
	// admin 保存创建测试卡密组所需的用户。
	admin, err := store.Users.GetByUsername(ctx, "admin")
	if err != nil {
		t.Fatal(err)
	}
	// cardID 保存模板变量绑定的赠品卡密组标识。
	cardID, err := store.Cards.Create(ctx, &db.CardFull{Name: "模板赠品库存", Type: "text", TextContent: "赠品码", Enabled: true, UserID: admin.ID})
	if err != nil {
		t.Fatal(err)
	}
	// sender 保存模板赠品实际发出的买家消息。
	sender := &testSender{}
	// executor 是注入测试数据库和消息发送器的动作执行器。
	executor := automationActionExecutor{store: store, senders: testSenderProvider{sender: sender}}
	// action 保存开启多件只发一份的模板赠品动作。
	action := db.AutomationAction{ActionType: ActionSendTemplate, SingleGiftPerOrder: true, ConfigJSON: "{}",
		TemplateMessages: []string{"赠品：{{cards.code}}"},
		TemplateBindings: []db.DeliveryTemplateBinding{{VariableKey: "code", CardID: cardID, CardName: "模板赠品库存", DeliveryCount: 1}}}
	// result、sendErr 保存模板发送统计与错误。
	result, sendErr := executor.sendTemplate(ctx, Task{AccountID: "cid", OrderID: "order", ChatID: "chat", BuyerID: "buyer", Quantity: "3", TriggerType: TriggerBuyerReviewed}, action)
	if sendErr != nil || result.sent != 1 || len(sender.texts) != 1 || sender.texts[0] != "赠品：赠品码" {
		t.Fatalf("模板赠品多件应只取一份 sent=%d texts=%v err=%v", result.sent, sender.texts, sendErr)
	}
}

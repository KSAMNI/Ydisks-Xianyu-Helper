package automation

import (
	"context"
	"errors"
	"sync"
	"testing"

	"xianyu-go/internal/db"
)

// manualGiftFixture 为 t 创建 completed 订单、启用规则和本地发送器，不访问平台。
func manualGiftFixture(t *testing.T) (*Center, *db.Order, *testSender) {
	t.Helper()
	// store、cleanup 是隔离 SQLite 和本次用例的资源释放责任。
	store, cleanup := newAutomationTestStore(t)
	t.Cleanup(cleanup)
	// ctx 是只用于本地夹具的根上下文。
	ctx := context.Background()
	// admin、readErr 是规则管理用户和身份读取结果。
	admin, readErr := store.Users.GetByUsername(ctx, "admin")
	if readErr != nil {
		t.Fatal(readErr)
	}
	// writeErr 是完整本地订单身份写入结果。
	if writeErr := store.Orders.Upsert(ctx, "manual-gift", db.OrderUpsertOpts{CookieID: "cid", ItemID: "gift-item", BuyerID: "buyer", ChatID: "chat", OrderStatus: "completed", Quantity: "3"}); writeErr != nil {
		t.Fatal(writeErr)
	}
	// ruleErr 是带严格评价时间窗的规则创建结果，人工必须明确越过窗口。
	if _, ruleErr := store.Automation.Create(ctx, db.AutomationRuleInput{UserID: admin.ID, CookieID: "cid", ItemID: "gift-item", Name: "赠品", TriggerType: TriggerBuyerReviewed, Enabled: true, ConfigJSON: `{"review_gift_max_hours":1}`, Actions: []db.AutomationActionInput{{ActionType: ActionSendText, MessageTemplate: "人工赠品", Enabled: true}}}); ruleErr != nil {
		t.Fatal(ruleErr)
	}
	// order、orderErr 是详情入口使用的最新订单快照。
	order, orderErr := store.Orders.Get(ctx, "manual-gift")
	if orderErr != nil {
		t.Fatal(orderErr)
	}
	// sender 是本地记录器，真实赠品运行保持原执行幂等。
	sender := &testSender{}
	return New(store, testSenderProvider{sender: sender}, nil), order, sender
}

// TestManualReviewGiftSharesWSKeyAndPreservesManualFact 验证 t 中人工越过窗口但不伪造评价时间，随后自动或人工均不能重复发送。
func TestManualReviewGiftSharesWSKeyAndPreservesManualFact(t *testing.T) {
	// center、order、sender 是当前本地赠品运行与身份快照。
	center, order, sender := manualGiftFixture(t)
	// ctx 是本次调用生命周期。
	ctx := context.Background()
	// result、giftErr 是明确人工赠品结果，无平台评价时间仍应按人工覆盖执行。
	result, giftErr := center.ManualReviewGift(ctx, order)
	if giftErr != nil || result.Started != 1 || len(sender.texts) != 1 {
		t.Fatalf("result=%+v sends=%d err=%v", result, len(sender.texts), giftErr)
	}
	// second、repeatErr 是相同人工请求，必须拒绝重复。
	second, repeatErr := center.ManualReviewGift(ctx, order)
	if !errors.Is(repeatErr, ErrReviewGiftAlreadyHandled) || second.Started != 0 {
		t.Fatalf("repeat=%+v err=%v", second, repeatErr)
	}
	// task 是相同订单自动评价事件，用共同运行键防重，不写虚构的平台阶段。
	task := Task{Source: "ws", AccountID: "cid", OrderRole: OrderRoleSeller, TriggerType: TriggerBuyerReviewed, OrderID: order.OrderID, ItemID: order.ItemID, BuyerID: order.BuyerID, ChatID: order.ChatID}
	// handleErr 是人工先执行后真实自动评价的共用键处理结果。
	if handleErr := center.HandleTask(ctx, task); handleErr != nil {
		t.Fatal(handleErr)
	}
	if len(sender.texts) != 1 {
		t.Fatal("自动与人工评价共用键后仍重复发送")
	}
	// factCount 是明确人工来源且无平台阶段的事实数量。
	var factCount int
	// queryErr 是非敏感人工来源事实数量的读取失败，不能按零条掩盖存储错误。
	if queryErr := center.store.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM order_review_facts WHERE source='manual' AND reason='operator_confirmed_review_gift' AND stage_code='' AND actor=''`).Scan(&factCount); queryErr != nil || factCount != 1 {
		t.Fatalf("manual facts=%d err=%v", factCount, queryErr)
	}
}

// TestManualReviewGiftRejectsCurrentIneligibleOrder 验证 t 中取消已发货、跨账号快照、暂停、停用和整单停用都不产生任何赠品。
func TestManualReviewGiftRejectsCurrentIneligibleOrder(t *testing.T) {
	// scenario 是当前需要失败关闭的本地状态变更。
	for _, scenario := range []string{"cancelled_shipped", "account_changed", "paused", "disabled", "stopped", "pending"} {
		// t 是当前状态分支的独立测试生命周期。
		t.Run(scenario, func(t *testing.T) {
			// center、order、sender 是独立订单快照与本地发送记录。
			center, order, sender := manualGiftFixture(t)
			// ctx 是状态变更与调用使用的生命周期。
			ctx := context.Background()
			// changeErr 是当前状态变更结果，夹具失败不得继续测试门禁。
			var changeErr error
			switch scenario {
			case "cancelled_shipped":
				_, changeErr = center.store.DB.ExecContext(ctx, `UPDATE orders SET order_status='cancelled',system_shipped=1 WHERE order_id=?`, order.OrderID)
			case "account_changed":
				_, changeErr = center.store.DB.ExecContext(ctx, `UPDATE orders SET chat_id='another-chat' WHERE order_id=?`, order.OrderID)
			case "paused":
				_, changeErr = center.store.Cookies.SetPause(ctx, "cid", 60)
			case "disabled":
				changeErr = center.store.Cookies.SetStatus(ctx, "cid", false)
			case "stopped":
				stopRuntimeOrder(t, center.store, Task{AccountID: "cid", OrderID: order.OrderID})
			case "pending":
				_, changeErr = center.store.DB.ExecContext(ctx, `UPDATE orders SET order_status='pending_ship' WHERE order_id=?`, order.OrderID)
			}
			if changeErr != nil {
				t.Fatal(changeErr)
			}
			// result、giftErr 是状态已变化的人工调用，不能用旧快照放行。
			result, giftErr := center.ManualReviewGift(ctx, order)
			if giftErr == nil || result.Started != 0 || len(sender.texts) != 0 {
				t.Fatalf("result=%+v sends=%d err=%v", result, len(sender.texts), giftErr)
			}
		})
	}
}

// TestManualReviewGiftConcurrentRequestsClaimOnce 验证 t 中两个明确人工请求竞争同一评价键只发一次。
func TestManualReviewGiftConcurrentRequestsClaimOnce(t *testing.T) {
	// center、order、sender 是共享原子数据库领取的本地运行。
	center, order, sender := manualGiftFixture(t)
	// wait 由测试拥有并等待两个调用退出，读取发送记录前全部 Join。
	var wait sync.WaitGroup
	wait.Add(2)
	// worker 是当前并发请求序号，发送器只有领取成功者访问。
	for worker := 0; worker < 2; worker++ {
		// 回调执行一个人工请求并在返回时向测试 Join，不启动遗留后台任务。
		go func() {
			defer wait.Done()
			_, _ = center.ManualReviewGift(context.Background(), order)
		}()
	}
	wait.Wait()
	if len(sender.texts) != 1 {
		t.Fatalf("concurrent sends=%d", len(sender.texts))
	}
}

package automation

import (
	"context"
	"testing"

	"xianyu-go/internal/db"
)

// TestEventFactRecorderConfirmWithReviewMarksCompletion 验证“确认收货带评价”卡片同时写入评价时间与订单完成时间，
// 避免这类订单既拿不到赠品触发条件，也被求评价扫描漏掉。
func TestEventFactRecorderConfirmWithReviewMarksCompletion(t *testing.T) {
	// store、cleanup 保存测试数据库和清理函数。
	store, cleanup := newAutomationTestStore(t)
	defer cleanup()
	// ctx 是测试共用的上下文。
	ctx := context.Background()
	// orderID 是本次事件对应的订单。
	const orderID = "confirm-rate-order"
	// err 保存订单事实写入错误。
	if err := store.Orders.Upsert(ctx, orderID, db.OrderUpsertOpts{CookieID: "cid", ItemID: "item-1"}); err != nil {
		t.Fatal(err)
	}
	// recorder 是只写事实的事件记录组件。
	recorder := newEventFactRecorder(store)
	// recordErr 保存事实写入错误。
	if recordErr := recorder.record(ctx, Task{AccountID: "cid", TriggerType: TriggerBuyerReviewed, OrderID: orderID, OrderStatus: "completed"}); recordErr != nil {
		t.Fatalf("写入评价事实失败: %v", recordErr)
	}
	// order、err 保存回读的订单事实。
	order, err := store.Orders.Get(ctx, orderID)
	if err != nil {
		t.Fatal(err)
	}
	if order.BuyerReviewedAt == "" {
		t.Fatal("确认收货带评价必须写入 buyer_reviewed_at")
	}
	if order.CompletedAt == "" {
		t.Fatal("确认收货带评价必须同时写入 completed_at")
	}
}

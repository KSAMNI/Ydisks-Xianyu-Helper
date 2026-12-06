package automation

import (
	"context"
	"testing"

	"xianyu-go/internal/db"
)

// TestEventFactRecorderReceiptConfirmOnlyMarksCompletion 回归验证“买家确认收货”卡片只写入订单完成时间，
// 绝不写入 buyer_reviewed_at：线上买家仅确认收货、未提交评价时平台就会推送该卡片，
// 一旦误写评价时间，求评价扫描会把这类订单当成“已评价”而永久跳过。
func TestEventFactRecorderReceiptConfirmOnlyMarksCompletion(t *testing.T) {
	// store、cleanup 保存测试数据库和清理函数。
	store, cleanup := newAutomationTestStore(t)
	defer cleanup()
	// ctx 是测试共用的上下文。
	ctx := context.Background()
	// orderID 是本次事件对应的订单。
	const orderID = "receipt-confirm-order"
	// err 保存订单事实写入错误。
	if err := store.Orders.Upsert(ctx, orderID, db.OrderUpsertOpts{CookieID: "cid", ItemID: "item-1"}); err != nil {
		t.Fatal(err)
	}
	// recorder 是只写事实的事件记录组件。
	recorder := newEventFactRecorder(store)
	// recordErr 保存确认收货事实写入错误。
	if recordErr := recorder.record(ctx, Task{AccountID: "cid", TriggerType: TriggerOrderCompleted, OrderID: orderID, OrderStatus: "completed"}); recordErr != nil {
		t.Fatalf("写入订单完成事实失败: %v", recordErr)
	}
	// order、err 保存回读的订单事实。
	order, err := store.Orders.Get(ctx, orderID)
	if err != nil {
		t.Fatal(err)
	}
	if order.CompletedAt == "" {
		t.Fatal("买家确认收货必须写入 completed_at")
	}
	if order.BuyerReviewedAt != "" {
		t.Fatalf("买家确认收货不得写入 buyer_reviewed_at，实际=%q", order.BuyerReviewedAt)
	}
}

// TestEventFactRecorderBuyerReviewedMarksReviewTime 验证只有买家真正完成评价的事件才写入 buyer_reviewed_at。
func TestEventFactRecorderBuyerReviewedMarksReviewTime(t *testing.T) {
	// store、cleanup 保存测试数据库和清理函数。
	store, cleanup := newAutomationTestStore(t)
	defer cleanup()
	// ctx 是测试共用的上下文。
	ctx := context.Background()
	// orderID 是本次事件对应的订单。
	const orderID = "buyer-reviewed-order"
	// err 保存订单事实写入错误。
	if err := store.Orders.Upsert(ctx, orderID, db.OrderUpsertOpts{CookieID: "cid", ItemID: "item-1"}); err != nil {
		t.Fatal(err)
	}
	// recorder 是只写事实的事件记录组件。
	recorder := newEventFactRecorder(store)
	// recordErr 保存买家评价事实写入错误。
	if recordErr := recorder.record(ctx, Task{AccountID: "cid", TriggerType: TriggerBuyerReviewed, OrderID: orderID}); recordErr != nil {
		t.Fatalf("写入买家评价事实失败: %v", recordErr)
	}
	// order、err 保存回读的订单事实。
	order, err := store.Orders.Get(ctx, orderID)
	if err != nil {
		t.Fatal(err)
	}
	if order.BuyerReviewedAt == "" {
		t.Fatal("买家完成评价必须写入 buyer_reviewed_at")
	}
}

package automation

import (
	"context"
	"testing"

	"xianyu-go/internal/db"
)

// seedAfterSaleSellerEvidence 为 t 的 store 提供明确本地卖家证据；task 仅用非敏感订单商品买家会话字段，不请求平台。
func seedAfterSaleSellerEvidence(t *testing.T, store *db.Store, task Task) {
	t.Helper()
	// ctx 是本地证据夹具生命周期。
	ctx := context.Background()
	if task.ItemID != "" {
		// itemErr 是当前账号的历史卖家商品写入结果，unknown 评价必须由该证据证明角色。
		if itemErr := store.Items.Upsert(ctx, &db.ItemInfoRow{CookieID: task.AccountID, ItemID: task.ItemID, ItemTitle: "历史卖家商品"}); itemErr != nil {
			t.Fatal(itemErr)
		}
		return
	}
	// orderID 是当前任务明确订单号，缺失时仅使用同一 updateKey 的精确订单事实。
	orderID := task.OrderID
	if orderID == "" {
		_, orderID = parseUpdateKey(task.UpdateKey)
	}
	// orderErr 是已有本地卖家订单事实，不用无角色系统文案推断归属。
	if orderErr := store.Orders.Upsert(ctx, orderID, db.OrderUpsertOpts{CookieID: task.AccountID, ChatID: task.ChatID, BuyerID: task.BuyerID, OrderStatus: "completed"}); orderErr != nil {
		t.Fatal(orderErr)
	}
}

// TestAfterSaleUnknownBuyerCopyNeverCreatesSellerOrder 验证 t 中缺少本地卖家证据的买家侧确认收货与评价不能创建订单。
func TestAfterSaleUnknownBuyerCopyNeverCreatesSellerOrder(t *testing.T) {
	// store、cleanup 是隔离 SQLite 和资源清理责任。
	store, cleanup := newAutomationTestStore(t)
	defer cleanup()
	// center 是不具备任何平台依赖的本地自动化中心。
	center := New(store, testSenderProvider{sender: &testSender{}}, nil)
	// trigger 是当前买家侧售后阶段，不得因文案推断为卖家。
	for _, trigger := range []string{TriggerOrderCompleted, TriggerBuyerReviewed} {
		// task 是当前账号无订单无历史商品的买家副本。
		task := Task{Source: "ws", AccountID: "cid", TriggerType: trigger, OrderID: "foreign-order", ItemID: "foreign-item"}
		// accepted、reason、gateErr 是本地证据门禁结果，不产生持久化副作用。
		_, accepted, reason, gateErr := center.authorizeWebSocketSellerTask(context.Background(), task)
		if gateErr != nil || accepted || reason != reasonAfterSaleNotLocalItem {
			t.Fatalf("accepted=%v reason=%s err=%v", accepted, reason, gateErr)
		}
	}
}

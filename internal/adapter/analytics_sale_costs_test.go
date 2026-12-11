package adapter

import (
	"context"
	"testing"
	"time"
	analyticsapp "xianyu-go/internal/application/analytics"
	"xianyu-go/internal/db"
)

// TestAnalyticsSoldCostScope 验证成本只按同用户、账号、订单的 sold 台账关联，历史订单可用全部范围统计且不泄露卡密。
func TestAnalyticsSoldCostScope(t *testing.T) {
	// store、cleanup 为本地 SQLite 测试仓储及关闭责任。
	store, cleanup := newAdapterTestStore(t)
	defer cleanup()
	// ctx 是纯本地数据库上下文；owner、err 是固定夹具用户与读取错误。
	ctx := context.Background()
	// owner、err 保存固定用户的非敏感身份与数据库读取错误。
	owner, err := store.Users.GetByUsername(ctx, "admin")
	if err != nil {
		t.Fatal(err)
	}
	// cardID、err 是成本为125分的数据卡标识和创建错误。
	cardID, err := store.Cards.Create(ctx, &db.CardFull{Name: "成本测试", Type: "data", DataContent: "a\nb\nc", Enabled: true, UserID: owner.ID, UnitCostCents: 125})
	if err != nil {
		t.Fatal(err)
	}
	// err 保存已发货历史订单创建错误。
	if err := store.Orders.Upsert(ctx, "cost-order", db.OrderUpsertOpts{CookieID: "cid", Amount: "0.30", OrderStatus: "shipped", CreatedAt: "2020-01-01 00:00:00"}); err != nil {
		t.Fatal(err)
	}
	// soldID、err 是同订单正确账号预留记录及错误，确认后才参与统计。
	_, soldID, err := store.Cards.ReserveBatchData(ctx, cardID, db.CardSaleMeta{CookieID: "cid", OrderID: "cost-order"})
	if err != nil {
		t.Fatal(err)
	}
	// err 保存 sold 确认错误。
	if err := store.Cards.MarkSaleRecordsSold(ctx, soldID); err != nil {
		t.Fatal(err)
	}
	// err 保存同订单仍 reserved 的另一条卡密，必须排除。
	if _, _, err := store.Cards.ReserveBatchData(ctx, cardID, db.CardSaleMeta{CookieID: "cid", OrderID: "cost-order"}); err != nil {
		t.Fatal(err)
	}
	// foreignID、err 为同订单但错账号的记录，sold 后也不能计入。
	_, foreignID, err := store.Cards.ReserveBatchData(ctx, cardID, db.CardSaleMeta{CookieID: "other", OrderID: "cost-order"})
	if err != nil {
		t.Fatal(err)
	}
	// err 保存错账号台账确认错误。
	if err := store.Cards.MarkSaleRecordsSold(ctx, foreignID); err != nil {
		t.Fatal(err)
	}
	// stats、err 为全部历史销售用例结果，不传日期不能过滤六年前的订单。
	stats, err := analyticsapp.NewService(NewAnalyticsRepository(store)).SalesStats(ctx, analyticsapp.Query{UserID: owner.ID, Location: time.UTC})
	if err != nil {
		t.Fatal(err)
	}
	if stats.SalesAmount != 0.30 || stats.TotalCostCents != 125 || stats.GrossProfitCents != -95 || stats.CostedOrders != 1 || len(stats.Daily) != 1 {
		t.Fatal("销售成本隔离与历史时间口径错误")
	}
	// other、err 为不拥有该账号的用户统计，不得返回成本或金额。
	other, err := analyticsapp.NewService(NewAnalyticsRepository(store)).SalesStats(ctx, analyticsapp.Query{UserID: owner.ID + 99})
	if err != nil || other.SalesOrders != 0 || other.TotalCostCents != 0 {
		t.Fatal("跨用户销售统计隔离失败")
	}
}

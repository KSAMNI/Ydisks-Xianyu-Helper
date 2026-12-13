package db

import (
	"context"
	"testing"
)

// TestOrders_ListForUserSearchByCardContentAndBuyerContext 验证订单列表可按已发卡密、买家备注反搜并支持精确买家筛选。
func TestOrders_ListForUserSearchByCardContentAndBuyerContext(t *testing.T) {
	// s、cleanup 是本用例使用的隔离测试数据库与清理函数。
	s, cleanup := newTestDB(t)
	defer cleanup()
	// ctx 是测试使用的根上下文。
	ctx := context.Background()
	// uid、cid、cardID 是卡密组所有者、账号与卡密组标识；库存为 k1、k2、k3。
	uid, cid, cardID := seedSaleCard(t, s)
	// 两笔待发货订单分属不同买家，用于区分卡密反搜与备注反搜的命中范围。
	if upsertErr := s.Orders.Upsert(ctx, "o1", OrderUpsertOpts{CookieID: cid, ItemID: "i1", BuyerID: "b1", OrderStatus: "pending_ship"}); upsertErr != nil {
		t.Fatal(upsertErr)
	}
	// upsertErr 保存第二位买家订单的写入错误，确保精确筛选有不同买家的对照。
	if upsertErr := s.Orders.Upsert(ctx, "o2", OrderUpsertOpts{CookieID: cid, ItemID: "i1", BuyerID: "b2", OrderStatus: "pending_ship"}); upsertErr != nil {
		t.Fatal(upsertErr)
	}
	// 订单 o1 已发出卡密 k1，粘贴卡密到订单页必须能反查到该订单。
	if _, _, reserveErr := s.Cards.ReserveBatchData(ctx, cardID, CardSaleMeta{CookieID: cid, OrderID: "o1", ItemID: "i1", BuyerID: "b1"}); reserveErr != nil {
		t.Fatal(reserveErr)
	}
	// 买家 b2 的本地备注是订单 o2 的可搜索标记。
	if _, noteErr := s.Chats.SaveBuyerNote(ctx, ChatBuyerNote{CookieID: cid, BuyerID: "b2", Content: "急件-上海"}); noteErr != nil {
		t.Fatal(noteErr)
	}
	// foreignRecordErr 保存伪造同账号同订单但不同台账所有者的写入结果，直接验证 EXISTS 内部隔离而非外层账号过滤。
	if _, foreignRecordErr := s.DB.ExecContext(ctx, `INSERT INTO card_sale_records (user_id,card_id,card_name,card_type,content,status,cookie_id,order_id,created_at) VALUES (?,?,?,?,?,?,?,?,?)`, uid+1, cardID, "其他用户", "data", "foreign-secret", SaleStatusSold, cid, "o1", 1); foreignRecordErr != nil {
		t.Fatal(foreignRecordErr)
	}
	// isolated、isolatedTotal、isolatedErr 保存当前用户反搜外来台账的结果，必须无命中。
	isolated, isolatedTotal, isolatedErr := s.Orders.ListForUser(ctx, OrderListFilter{UserID: uid, Search: "foreign-secret", Limit: 20})
	if isolatedErr != nil || isolatedTotal != 0 || len(isolated) != 0 {
		t.Fatal("同账号同订单的其他用户台账不得参与反搜")
	}
	// literal 是包含 LIKE 特殊字符的搜索词，必须按字面值查找而不是扩大匹配范围。
	for _, literal := range []string{"%", "_", "!"} {
		// literalRows、literalTotal、literalErr 保存字面通配符的查询结果及读取错误。
		literalRows, literalTotal, literalErr := s.Orders.ListForUser(ctx, OrderListFilter{UserID: uid, Search: literal, Limit: 20})
		if literalErr != nil || literalTotal != 0 || len(literalRows) != 0 {
			t.Fatalf("搜索特殊字符 %q 必须安全转义", literal)
		}
	}

	// searchCases 是表驱动的搜索场景，欲命中的订单号是 want。
	searchCases := []struct {
		search string
		want   string
	}{
		{"K1", "o1"},
		{"急件", "o2"},
	}
	// item 是当前遍历的搜索场景。
	for _, item := range searchCases {
		// rows、total、err 是当前场景的订单列表查询结果与错误。
		rows, total, err := s.Orders.ListForUser(ctx, OrderListFilter{UserID: uid, Search: item.search, Limit: 20})
		if err != nil || total != 1 || len(rows) != 1 || rows[0].OrderID != item.want {
			t.Fatalf("搜索 %q: rows=%+v total=%d err=%v", item.search, rows, total, err)
		}
	}
	// 精确买家筛选忽略首尾空白，只返回该买家的订单。
	rows, total, filterErr := s.Orders.ListForUser(ctx, OrderListFilter{UserID: uid, BuyerID: " b2 ", Limit: 20})
	if filterErr != nil || total != 1 || len(rows) != 1 || rows[0].OrderID != "o2" {
		t.Fatalf("买家筛选: rows=%+v total=%d err=%v", rows, total, filterErr)
	}
	// 其他用户搜索同一卡密不得命中任何订单，台账子查询必须按所有者隔离。
	foreign, foreignTotal, foreignErr := s.Orders.ListForUser(ctx, OrderListFilter{UserID: uid + 1, Search: "k1", Limit: 20})
	if foreignErr != nil || foreignTotal != 0 || len(foreign) != 0 {
		t.Fatalf("跨用户不得命中: rows=%+v total=%d err=%v", foreign, foreignTotal, foreignErr)
	}
}

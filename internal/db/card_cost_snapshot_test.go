package db

import (
	"context"
	"testing"
)

// TestCardCostSnapshotIsImmutable 验证预留事务固定成本、后改成本不影响旧台账、reserved 与 sold 状态和跨用户隔离。
func TestCardCostSnapshotIsImmutable(t *testing.T) {
	// store、cleanup 保存独立 SQLite 测试仓储及清理，不访问生产数据库。
	store, cleanup := newTestDB(t)
	defer cleanup()
	// ctx 是本地数据库测试上下文；userID、cookieID、cardID 为当前所有者、账号与数据卡标识。
	ctx := context.Background()
	// userID、cookieID、cardID 是本地夹具的所有者、账号与卡密组标识。
	userID, cookieID, cardID := seedSaleCard(t, store)
	// err 保存初始成本写入错误。
	if _, err := store.DB.Exec(`UPDATE cards SET unit_cost_cents=125 WHERE id=?`, cardID); err != nil {
		t.Fatal(err)
	}
	// first 是首条预留台账标识，成本在库存事务内固定。
	_, first, err := store.Cards.ReserveBatchData(ctx, cardID, CardSaleMeta{CookieID: cookieID, OrderID: "cost-order"})
	if err != nil {
		t.Fatal(err)
	}
	// err 保存预留之后修改卡成本的数据库错误。
	if _, err := store.DB.Exec(`UPDATE cards SET unit_cost_cents=250 WHERE id=?`, cardID); err != nil {
		t.Fatal(err)
	}
	// err 保存首次台账确认售出的错误。
	if err := store.Cards.MarkSaleRecordsSold(ctx, first); err != nil {
		t.Fatal(err)
	}
	// second 保存改成本后的下一条预留台账。
	_, second, err := store.Cards.ReserveBatchData(ctx, cardID, CardSaleMeta{CookieID: cookieID, OrderID: "cost-order"})
	if err != nil {
		t.Fatal(err)
	}
	// page 保存所有者的两条记录，旧成本不变，新记录读取新成本。
	page, err := store.Cards.ListSaleRecords(ctx, CardSaleQuery{UserID: userID, CardID: cardID})
	if err != nil || len(page.Records) != 2 {
		t.Fatal("成本台账读取失败")
	}
	if page.Records[0].ID != second || page.Records[0].CostCents != 250 || page.Records[0].Status != SaleStatusReserved || page.Records[1].CostCents != 125 || page.Records[1].Status != SaleStatusSold {
		t.Fatal("售出台账成本快照或状态错误")
	}
	// other 保存不同用户的查询，不能泄露任何售出台账。
	other, err := store.Cards.ListSaleRecords(ctx, CardSaleQuery{UserID: userID + 1, CardID: cardID})
	if err != nil || len(other.Records) != 0 {
		t.Fatal("跨用户成本台账隔离失败")
	}
	// err 保存数据库拒绝负成本的结果。
	if _, err := store.DB.Exec(`UPDATE cards SET unit_cost_cents=-1 WHERE id=?`, cardID); err == nil {
		t.Fatal("数据库必须拒绝负成本")
	}
}

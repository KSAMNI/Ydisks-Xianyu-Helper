package analytics

import (
	"context"
	"testing"
	"time"
)

// TestSalesMoneyCostsAndDuplicates 集中验证三列互不抵扣、金额未知/异常不计数、重复去重、已售成本快照和负毛利。
func TestSalesMoneyCostsAndDuplicates(t *testing.T) {
	// repository 是纯本地逐单投影替身，成本已经由仓储过滤为 sold 台账。
	repository := &analyticsRepositoryFake{salesDaily: []SalesDailyRecord{
		{OrderID: "a", Amount: "￥0.10", Status: "3", CreatedAt: "2026-01-01 00:00:00", CostCents: 40},
		{OrderID: "a", Amount: "￥0.10", Status: "3", CreatedAt: "2026-01-01 00:00:00", CostCents: 40},
		{OrderID: "b", Amount: "0.20", Status: "11", CreatedAt: "2026-01-01 00:00:00"},
		{OrderID: "refund", Amount: "1", Status: "cancelled", CreatedAt: "2026-01-01 00:00:00", CostCents: 500},
		{OrderID: "unknown", Amount: "", Status: "shipped", CreatedAt: "2026-01-01 00:00:00", CostCents: 200},
		{OrderID: "bad", Amount: "1,23", Status: "shipped", CreatedAt: "2026-01-01 00:00:00"},
		{OrderID: "huge", Amount: "10000000.01", Status: "shipped", CreatedAt: "2026-01-01 00:00:00"},
		{OrderID: "unpaid", Amount: "5", Status: "pending_ship", CreatedAt: "2026-01-01 00:00:00"},
	}}
	// result、err 是全部历史统计，不传日期时不得静默缩窄为七天。
	result, err := NewService(repository).SalesStats(context.Background(), Query{UserID: 1, Location: time.UTC})
	if err != nil {
		t.Fatal(err)
	}
	if result.SalesAmount != 0.30 || result.ReceivedAmount != 0.20 || result.RefundedAmount != 1 || result.SalesOrders != 2 || result.ReceivedOrders != 1 || result.RefundedOrders != 1 {
		t.Fatal("互不抵扣整数分统计口径错误")
	}
	if result.TotalCostCents != 40 || result.GrossProfitCents != -10 || result.CostedOrders != 1 {
		t.Fatal("成本应只计销售订单快照，毛利允许负值")
	}
	if len(result.Daily) != 1 || result.Daily[0].OrderCount != 3 || result.Daily[0].SalesAmount != 0.30 {
		t.Fatal("每日金额或去重订单数错误")
	}
}

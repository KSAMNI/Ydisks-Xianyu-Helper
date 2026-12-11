package adapter

import (
	"context"
	"strings"
	"testing"
	"time"

	analyticsapp "xianyu-go/internal/application/analytics"
	"xianyu-go/internal/db"
)

// TestOrderTimeTextExpressionDialects 验证三种方言都把订单时间列输出为可解析文本。
// PostgreSQL/MySQL 的 timestamp 列一旦与空串直接 COALESCE 会报 SQLSTATE 22007，因此必须使用格式化表达式。
func TestOrderTimeTextExpressionDialects(t *testing.T) {
	// cases 保存各方言的期望表达式；want 是 orderTimeTextExpression 必须返回的完整文本。
	cases := []struct {
		name    string
		dialect db.Dialect
		want    string
	}{
		{name: "postgres", dialect: db.DialectPostgres, want: `COALESCE(TO_CHAR(created_at,'YYYY-MM-DD HH24:MI:SS'),'')`},
		{name: "mysql", dialect: db.DialectMySQL, want: `COALESCE(DATE_FORMAT(created_at,'%Y-%m-%d %H:%i:%s'),'')`},
		{name: "sqlite", dialect: db.DialectSQLite, want: `COALESCE(created_at,'')`},
	}
	// tc 是当前待验证的方言表达式用例。
	for _, tc := range cases {
		// tc 是当前用例的独立副本，避免闭包捕获循环变量。
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			// got 是当前方言实际生成的时间文本表达式。
			got := orderTimeTextExpression(tc.dialect, "created_at")
			if got != tc.want {
				t.Fatalf("时间文本表达式错误: dialect=%s got=%q want=%q", tc.name, got, tc.want)
			}
		})
	}
}

// TestAnalyticsSelectBuildersUseDialectTimeText 验证销售统计与逐单统计查询都使用方言时间表达式。
// 只要有一个构造器退回把 timestamp 列与空串直接 COALESCE，PostgreSQL 上的销售统计和经营数据就会整体 500。
func TestAnalyticsSelectBuildersUseDialectTimeText(t *testing.T) {
	// builders 保存需要逐方言检查的统计查询构造器。
	builders := []struct {
		name string
		// build 按方言返回完整的统计查询前缀。
		build func(db.Dialect) string
	}{
		{name: "salesDaily", build: salesDailySelectSQL},
		{name: "amountRows", build: amountRowsSelectSQL},
	}
	// dialects 保存必须覆盖的三种方言；SQLite 保留原有空串兜底，两种外部方言必须格式化时间列。
	dialects := []db.Dialect{db.DialectSQLite, db.DialectMySQL, db.DialectPostgres}
	// builder 是当前待检查的查询构造器。
	for _, builder := range builders {
		// builder 是当前构造器的独立副本，避免闭包捕获循环变量。
		builder := builder
		// dialect 是当前待检查的数据库方言。
		for _, dialect := range dialects {
			// dialect 是当前方言的独立副本，避免闭包捕获循环变量。
			dialect := dialect
			t.Run(builder.name+"/"+string(dialect), func(t *testing.T) {
				// sql 是当前构造器在该方言下生成的查询文本。
				sql := builder.build(dialect)
				// expected 是该方言必须出现的时间文本表达式。
				expected := orderTimeTextExpression(dialect, "created_at")
				if !strings.Contains(sql, expected) {
					t.Fatalf("统计查询缺少方言时间表达式: dialect=%s sql=%s", dialect, sql)
				}
				if dialect == db.DialectSQLite {
					return
				}
				if strings.Contains(sql, "COALESCE(created_at,'')") {
					t.Fatalf("统计查询仍把 timestamp 列与空串 COALESCE: dialect=%s sql=%s", dialect, sql)
				}
			})
		}
	}
}

// TestAnalyticsSalesStatsNullCreatedAt 验证 SQLite 下 created_at 为 NULL 的订单仍计入总额且不生成日期分组。
// 该用例守住时间文本兜底分支：NULL 转成空串后由应用层按缺失时间处理，不能报错也不能丢金额。
func TestAnalyticsSalesStatsNullCreatedAt(t *testing.T) {
	// store、cleanup 为本地 SQLite 测试仓储及关闭责任。
	store, cleanup := newAdapterTestStore(t)
	defer cleanup()
	// ctx 是纯本地数据库上下文。
	ctx := context.Background()
	// owner、err 保存固定夹具用户及其读取错误。
	owner, err := store.Users.GetByUsername(ctx, "admin")
	if err != nil {
		t.Fatal(err)
	}
	// err 保存缺失创建时间订单的写入错误。
	if err := store.Orders.Upsert(ctx, "null-created-at", db.OrderUpsertOpts{CookieID: "cid", Amount: "12.34", OrderStatus: "completed", CreatedAt: "2020-01-01 00:00:00"}); err != nil {
		t.Fatal(err)
	}
	// err 保存把创建时间置空的更新错误，模拟历史数据缺失时间。
	if _, err := store.DB.ExecContext(ctx, `UPDATE orders SET created_at=NULL WHERE order_id=?`, "null-created-at"); err != nil {
		t.Fatal(err)
	}
	// stats、err 是缺失时间订单的销售统计结果及错误。
	stats, err := analyticsapp.NewService(NewAnalyticsRepository(store)).SalesStats(ctx, analyticsapp.Query{UserID: owner.ID, Location: time.UTC})
	if err != nil {
		t.Fatalf("缺失创建时间的销售统计不应失败: %v", err)
	}
	if stats.SalesOrders != 1 || stats.ReceivedOrders != 1 || stats.SalesAmount != 12.34 || len(stats.Daily) != 0 {
		t.Fatalf("缺失创建时间的销售统计口径错误: %+v", stats)
	}
}

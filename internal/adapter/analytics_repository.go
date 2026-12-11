package adapter

import (
	"context"
	"strings"

	analyticsapp "xianyu-go/internal/application/analytics"
	"xianyu-go/internal/db"
	"xianyu-go/internal/money"
)

// AnalyticsRepository 将 Store 的只读查询能力适配为订单分析应用 Port。
type AnalyticsRepository struct {
	// store 保存数据库聚合入口，仅由该基础设施适配器访问。
	store *db.Store
}

// NewAnalyticsRepository 构造订单分析查询适配器。
func NewAnalyticsRepository(store *db.Store) *AnalyticsRepository {
	return &AnalyticsRepository{store: store}
}

// DashboardStats 返回用户范围内的仪表盘计数，不读取账号凭证字段。
func (r *AnalyticsRepository) DashboardStats(ctx context.Context, userID int64) (analyticsapp.DashboardStats, error) {
	// stats 保存基础统计结果。
	stats := analyticsapp.DashboardStats{}
	// queries 保存用户范围内的固定计数查询及其目标字段。
	queries := []struct {
		// query 是当前统计项的 SQL。
		query string
		// target 是统计项写入结果的字段名称。
		target string
	}{
		{query: `SELECT COUNT(*) FROM cookies WHERE user_id=?`, target: "cookies"},
		{query: `SELECT COUNT(*) FROM cards WHERE user_id=?`, target: "cards"},
		{query: `SELECT COUNT(*) FROM keywords k WHERE EXISTS (SELECT 1 FROM cookies c WHERE c.id=k.cookie_id AND c.user_id=?)`, target: "keywords"},
		{query: `SELECT COUNT(*) FROM orders o WHERE o.deleted_at IS NULL AND EXISTS (SELECT 1 FROM cookies c WHERE c.id=o.cookie_id AND c.user_id=?)`, target: "orders"},
	}
	// item 是当前遍历的仪表盘统计项。
	for _, item := range queries {
		// count 是当前统计项的数据库结果。
		var count int64
		if // err 是当前统计项查询错误。
		err := r.store.Analytics.QueryRowContext(ctx, item.query, userID).Scan(&count); err != nil {
			return analyticsapp.DashboardStats{}, err
		}
		switch item.target {
		case "cookies":
			stats.TotalCookies = count
		case "cards":
			stats.TotalCards = count
		case "keywords":
			stats.TotalKeywords = count
		case "orders":
			stats.TotalOrders = count
		}
	}
	// activeCookies 是没有明确禁用记录的账号数量。
	var activeCookies int64
	if // err 是活跃账号统计查询错误。
	err := r.store.Analytics.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM cookies c WHERE c.user_id=?
		  AND NOT EXISTS (SELECT 1 FROM cookie_status cs WHERE cs.cookie_id=c.id AND cs.enabled=0)
	`, userID).Scan(&activeCookies); err != nil {
		return analyticsapp.DashboardStats{}, err
	}
	stats.ActiveCookies = activeCookies
	return stats, nil
}

// AvailableCardStock 计算启用数据卡密组中的非空卡密行数，不向应用层传递卡密内容。
func (r *AnalyticsRepository) AvailableCardStock(ctx context.Context, userID int64) (int64, error) {
	if r == nil || r.store == nil || r.store.Cards == nil {
		return 0, db.ErrNotFound
	}
	// stock、stockErr 保存 db 层在不泄露卡密正文时计算出的可用库存数量及错误。
	stock, stockErr := r.store.Cards.AvailableDataStock(ctx, userID)
	if stockErr != nil {
		return 0, stockErr
	}
	return stock, nil
}

// QueryRevenue 按 filter 的用户范围查询收益，金额仅以整数分聚合后转为兼容元字段。
func (r *AnalyticsRepository) QueryRevenue(ctx context.Context, filter analyticsapp.Filter) (analyticsapp.RevenueStats, error) {
	return r.revenueAmounts(ctx, filter)
}

// QueryDaily 返回 filter 范围内有效订单的日期原始记录，异常金额不参与计数。
func (r *AnalyticsRepository) QueryDaily(ctx context.Context, filter analyticsapp.Filter) ([]analyticsapp.DailyRecord, error) {
	// rows、err 保存经统一整数分校验的订单及读取错误。
	rows, err := r.amountRows(ctx, filter)
	if err != nil {
		return nil, err
	}
	// result 保存不含凭证的日期记录；row 为当前有效订单。
	result := make([]analyticsapp.DailyRecord, 0, len(rows))
	// row 是当前有效订单的原始日期和金额投影。
	for _, row := range rows {
		result = append(result, analyticsapp.DailyRecord{OrderID: row.id, Amount: row.amount, CreatedAt: row.created})
	}
	return result, nil
}

// QueryStatus 按 filter 的原始订单状态以整数分聚合，返回兼容元字段。
func (r *AnalyticsRepository) QueryStatus(ctx context.Context, filter analyticsapp.Filter) ([]analyticsapp.StatusRecord, error) {
	return r.statusAmounts(ctx, filter)
}

// QueryCity 按 filter 的收货城市以整数分聚合，返回兼容元字段。
func (r *AnalyticsRepository) QueryCity(ctx context.Context, filter analyticsapp.Filter) ([]analyticsapp.CityRecord, error) {
	return r.cityAmounts(ctx, filter)
}

// QueryItem 按 filter 的商品标识以整数分聚合，返回兼容元字段。
func (r *AnalyticsRepository) QueryItem(ctx context.Context, filter analyticsapp.Filter) ([]analyticsapp.ItemRecord, error) {
	return r.itemAmounts(ctx, filter)
}

// CountValidOrders 对 filter 范围逐单校验金额，返回有效订单数量。
func (r *AnalyticsRepository) CountValidOrders(ctx context.Context, filter analyticsapp.Filter) (int, error) {
	// rows、err 保存有效订单和查询错误。
	rows, err := r.amountRows(ctx, filter)
	return len(rows), err
}

// ListValidOrders 返回有效订单分页明细。
func (r *AnalyticsRepository) ListValidOrders(ctx context.Context, filter analyticsapp.Filter, limit, offset int) ([]analyticsapp.ValidOrderRecord, error) {
	// where、args 保存用户范围条件，金额在分页前统一以整数解析校验。
	where, args, _, _ := r.orderScope(filter, "orders.amount")
	// rows、err 是有效订单分页查询结果及错误。
	rows, err := r.store.Analytics.QueryContext(ctx, `
		SELECT orders.order_id, COALESCE(orders.item_id,''), COALESCE(item_info.item_title,''),
		       COALESCE(item_info.item_detail,''), COALESCE(orders.buyer_id,''), COALESCE(orders.quantity,'1'),
		       orders.amount, COALESCE(orders.order_status,'unknown'), COALESCE(orders.cookie_id,''), `+orderTimeTextExpression(r.store.Dialect, "orders.created_at")+`
		FROM orders LEFT JOIN item_info ON item_info.cookie_id=orders.cookie_id AND item_info.item_id=orders.item_id
		`+where+` ORDER BY orders.created_at DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	// records 是当前分页的有效订单字段。
	records := make([]analyticsapp.ValidOrderRecord, 0)
	for rows.Next() {
		// record 是当前订单的明细字段。
		var record analyticsapp.ValidOrderRecord
		if // err 是当前有效订单记录读取错误。
		err := rows.Scan(&record.OrderID, &record.ItemID, &record.ItemTitle, &record.ItemDetail, &record.BuyerID, &record.Quantity, &record.Amount, &record.Status, &record.CookieID, &record.CreatedAt); err != nil {
			return nil, err
		}
		// amountErr 保存金额格式或上限错误，异常订单不占用分页名额。
		if _, amountErr := money.ParseOrderAmountCents(record.Amount); amountErr != nil {
			continue
		}
		records = append(records, record)
	}
	if rows.Err() != nil {
		return nil, rows.Err()
	}
	if offset < 0 {
		offset = 0
	}
	if offset >= len(records) {
		return []analyticsapp.ValidOrderRecord{}, nil
	}
	records = records[offset:]
	if limit >= 0 && len(records) > limit {
		records = records[:limit]
	}
	return records, nil
}

// QuerySalesStatus 保留历史查询 Port，以整数分聚合 filter 范围内的原始状态。
func (r *AnalyticsRepository) QuerySalesStatus(ctx context.Context, filter analyticsapp.Filter) ([]analyticsapp.StatusRecord, error) {
	return r.statusAmounts(ctx, filter)
}

// QuerySalesDaily 返回 filter 范围的订单与已售成本快照，成本按用户、账号、订单同时关联，不读取卡密正文。
func (r *AnalyticsRepository) QuerySalesDaily(ctx context.Context, filter analyticsapp.Filter) ([]analyticsapp.SalesDailyRecord, error) {
	// where、args 保存订单范围，金额由应用服务统一整数解析。
	where, args, _, _ := r.orderScope(filter, "amount")
	// rows、err 是销售订单原始记录查询结果及错误。
	rows, err := r.store.Analytics.QueryContext(ctx, salesDailySelectSQL(r.store.Dialect)+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	// records 是销售按日聚合原始记录。
	records := make([]analyticsapp.SalesDailyRecord, 0)
	for rows.Next() {
		// record 是当前订单的原始统计字段。
		var record analyticsapp.SalesDailyRecord
		if // err 是当前销售订单记录读取错误。
		err := rows.Scan(&record.OrderID, &record.Amount, &record.Status, &record.CreatedAt, &record.CostCents); err != nil {
			return nil, err
		}
		records = append(records, record)
	}
	return records, rows.Err()
}

// salesDailySelectSQL 返回销售统计逐单查询的列清单与来源表，调用方按用户范围拼接 WHERE 条件。
// created_at 的物理类型随方言变化（PostgreSQL 为 timestamp），必须先经 orderTimeTextExpression 转成文本，
// 否则把 timestamp 列与空字符串直接 COALESCE 会在 PostgreSQL 解析阶段报 SQLSTATE 22007。
func salesDailySelectSQL(dialect db.Dialect) string {
	return `
		SELECT order_id, COALESCE(amount,''), COALESCE(order_status,'unknown'), ` + orderTimeTextExpression(dialect, "created_at") + `,
		COALESCE((SELECT SUM(s.cost_cents) FROM card_sale_records s WHERE s.status='sold' AND s.order_id=orders.order_id AND s.cookie_id=orders.cookie_id AND EXISTS(SELECT 1 FROM cookies c WHERE c.id=orders.cookie_id AND c.user_id=s.user_id)),0)
		FROM orders `
}

// orderScope 构造订单查询的用户、日期、状态和金额过滤条件。
func (r *AnalyticsRepository) orderScope(filter analyticsapp.Filter, amountColumn string) (string, []any, string, string) {
	// conditions 保存 SQL WHERE 条件片段。
	conditions := []string{"orders.deleted_at IS NULL"}
	// args 保存条件对应的参数值。
	args := make([]any, 0, len(filter.Statuses)+3)
	if filter.StartAt != "" {
		conditions = append(conditions, "orders.created_at >= ?")
		args = append(args, filter.StartAt)
	}
	if filter.EndBefore != "" {
		conditions = append(conditions, "orders.created_at < ?")
		args = append(args, filter.EndBefore)
	}
	if filter.UserID != 0 {
		conditions = append(conditions, "EXISTS (SELECT 1 FROM cookies WHERE cookies.id = orders.cookie_id AND cookies.user_id = ?)")
		args = append(args, filter.UserID)
	}
	if len(filter.Statuses) > 0 {
		// placeholders 是状态条件需要的占位符列表。
		placeholders := make([]string, len(filter.Statuses))
		// index 是当前状态占位符的序号。
		for index := range filter.Statuses {
			placeholders[index] = "?"
			args = append(args, filter.Statuses[index])
		}
		conditions = append(conditions, "orders.order_status IN ("+strings.Join(placeholders, ",")+")")
	}
	// where 是带 WHERE 前缀和尾随空格的条件文本。
	where := "WHERE " + strings.Join(conditions, " AND ") + " "
	// clean 是当前数据库方言清洗金额文本的表达式。
	clean := amountExpression(r.store.Orders.Dialect, amountColumn)
	return where, args, clean, " AND " + clean + " IS NOT NULL"
}

// amountExpression 返回当前数据库方言的安全金额表达式。
func amountExpression(dialect db.Dialect, column string) string {
	// clean 是移除货币符号和千分位后的金额文本表达式。
	clean := `TRIM(REPLACE(REPLACE(` + column + `, '¥', ''), ',', ''))`
	switch dialect {
	case db.DialectPostgres:
		return `CASE WHEN ` + clean + ` ~ '^[0-9]+([.][0-9]+)?$' THEN CAST(` + clean + ` AS DOUBLE PRECISION) END`
	case db.DialectMySQL:
		return `CASE WHEN ` + clean + ` REGEXP '^[0-9]+([.][0-9]+)?$' THEN CAST(` + clean + ` AS DOUBLE) END`
	default:
		return `CASE WHEN ` + clean + ` GLOB '[0-9]*' AND ` + clean + ` NOT GLOB '*[^0-9.]*' AND ` + clean + ` NOT GLOB '*.*.*' AND ` + clean + ` NOT LIKE '%.' THEN CAST(` + clean + ` AS REAL) END`
	}
}

// orderTimeTextExpression 返回当前方言把订单时间列统一输出为 "2006-01-02 15:04:05" 文本的表达式。
// 数据库会话时区固定为 UTC，因此格式化结果与 SQLite 中已存的 UTC 文本一致；
// PostgreSQL/MySQL 的时间列是 timestamp，不能直接与空串做 COALESCE（PostgreSQL 会在解析阶段报 22007），
// 必须先格式化成文本再兜底空串，保证应用层 parseDBTime 的解析模板在三种方言下相同。
func orderTimeTextExpression(dialect db.Dialect, column string) string {
	switch dialect {
	case db.DialectPostgres:
		return `COALESCE(TO_CHAR(` + column + `,'YYYY-MM-DD HH24:MI:SS'),'')`
	case db.DialectMySQL:
		return `COALESCE(DATE_FORMAT(` + column + `,'%Y-%m-%d %H:%i:%s'),'')`
	default:
		return `COALESCE(` + column + `,'')`
	}
}

// 确保基础设施适配器实现完整的订单分析应用 Port。
var _ analyticsapp.Repository = (*AnalyticsRepository)(nil)

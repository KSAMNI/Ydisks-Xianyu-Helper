package adapter

import (
	"context"
	"sort"
	analyticsapp "xianyu-go/internal/application/analytics"
	"xianyu-go/internal/db"
	"xianyu-go/internal/money"
)

// analyticsAmountRow 是不含凭证或卡密的逐单统计投影，金额仅以整数分参与聚合。
type analyticsAmountRow struct {
	// id、buyer、item、status、city、created 分别用于订单去重和统计维度，不读取账号凭证。
	id, buyer, item, status, city, created string
	// amount 保存数据库原始金额文本；cents 保存严格校验后的整数分。
	amount string
	cents  int64
}

// amountRows 按 filter 的用户、创建时间和状态读取订单，异常金额整单排除；ctx 由请求方取消，不访问平台。
func (r *AnalyticsRepository) amountRows(ctx context.Context, filter analyticsapp.Filter) ([]analyticsAmountRow, error) {
	// where、args 保存用户隔离的查询条件；金额格式由统一整数解析器验证，避免不同方言转换差异。
	where, args, _, _ := r.orderScope(filter, "amount")
	// rows、queryErr 保存逐单结果集及数据库错误。
	rows, queryErr := r.store.Analytics.QueryContext(ctx, amountRowsSelectSQL(r.store.Dialect)+where, args...)
	if queryErr != nil {
		return nil, queryErr
	}
	defer rows.Close()
	// result 保存有效订单；seen 防止重复原始记录重复计入。
	result := make([]analyticsAmountRow, 0)
	// seen 记录已纳入统计的订单标识，避免重复原始投影重复计费。
	seen := make(map[string]bool)
	for rows.Next() {
		// row 保存当前订单的非敏感统计投影。
		var row analyticsAmountRow
		// scanErr 是非敏感统计字段读取错误，失败不得返回部分统计。
		if scanErr := rows.Scan(&row.id, &row.buyer, &row.item, &row.status, &row.city, &row.created, &row.amount); scanErr != nil {
			return nil, scanErr
		}
		// cents、amountErr 保存整数分及格式或上限错误；异常金额不参与计数。
		cents, amountErr := money.ParseOrderAmountCents(row.amount)
		if amountErr != nil || seen[row.id] {
			continue
		}
		row.cents = cents
		seen[row.id] = true
		result = append(result, row)
	}
	return result, rows.Err()
}

// amountRowsSelectSQL 返回逐单统计查询的列清单与来源表，调用方按用户范围拼接 WHERE 条件。
// created_at 在 PostgreSQL/MySQL 上是 timestamp，必须经 orderTimeTextExpression 转成文本，
// 否则把 timestamp 列与空字符串直接 COALESCE 会让整个统计接口返回 500（PostgreSQL 报 SQLSTATE 22007）。
func amountRowsSelectSQL(dialect db.Dialect) string {
	return `SELECT order_id,COALESCE(buyer_id,''),COALESCE(item_id,''),COALESCE(order_status,'unknown'),COALESCE(receiver_city,''),` + orderTimeTextExpression(dialect, "created_at") + `,COALESCE(amount,'') FROM orders `
}

// revenueAmounts 从 filter 的有效订单以整数分累计收益，最后仅为兼容应用接口转成元。
func (r *AnalyticsRepository) revenueAmounts(ctx context.Context, filter analyticsapp.Filter) (analyticsapp.RevenueStats, error) {
	// rows、err 是有效逐单结果与读取错误。
	rows, err := r.amountRows(ctx, filter)
	if err != nil {
		return analyticsapp.RevenueStats{}, err
	}
	// total 为整数分总额；buyers、items 为非空身份集合，保持 COUNT DISTINCT 口径。
	var total int64
	// buyers、items 保存去重的买家和商品身份，兼容原有 COUNT DISTINCT 统计。
	buyers, items := make(map[string]bool), make(map[string]bool)
	// row 是当前参与收益累计的有效订单。
	for _, row := range rows {
		total += row.cents
		buyers[row.buyer] = true
		items[row.item] = true
	}
	// result 为兼容元字段的输出，平均值只在边界除法。
	result := analyticsapp.RevenueStats{TotalOrders: len(rows), TotalAmount: float64(total) / 100, UniqueBuyers: len(buyers), UniqueItems: len(items)}
	if len(rows) > 0 {
		result.AvgAmount = float64(total) / float64(len(rows)) / 100
	}
	return result, nil
}

// statusAmounts 按 filter 的原始状态聚合整数分，供一般订单与销售统计兼容查询共用。
func (r *AnalyticsRepository) statusAmounts(ctx context.Context, filter analyticsapp.Filter) ([]analyticsapp.StatusRecord, error) {
	// rows、err 保存有效逐单查询结果与错误。
	rows, err := r.amountRows(ctx, filter)
	if err != nil {
		return nil, err
	}
	// counts、totals 分别保存状态订单数与整数分总额。
	counts, totals := make(map[string]int), make(map[string]int64)
	// row 是当前按原始状态累计的订单。
	for _, row := range rows {
		counts[row.status]++
		totals[row.status] += row.cents
	}
	// result 保存兼容的元字段，排序保证稳定输出。
	result := make([]analyticsapp.StatusRecord, 0, len(counts))
	// status、count 是当前原始状态与订单数。
	for status, count := range counts {
		result = append(result, analyticsapp.StatusRecord{Status: status, Count: count, Amount: float64(totals[status]) / 100})
	}
	sort.Slice(result, func( /* i、j 是待比较状态的位置，订单数相等时按状态稳定排序。 */ i, j int) bool {
		if result[i].Count == result[j].Count {
			return result[i].Status < result[j].Status
		}
		return result[i].Count > result[j].Count
	})
	return result, nil
}

// cityAmounts 按 filter 的有效订单以整数分累计城市金额，最多返回五十个城市。
func (r *AnalyticsRepository) cityAmounts(ctx context.Context, filter analyticsapp.Filter) ([]analyticsapp.CityRecord, error) {
	// rows、err 保存有效逐单查询结果与错误。
	rows, err := r.amountRows(ctx, filter)
	if err != nil {
		return nil, err
	}
	// counts、totals 分别保存城市订单数与整数分总额。
	counts, totals := make(map[string]int), make(map[string]int64)
	// row 是当前城市累计的有效订单，空城市不参与。
	for _, row := range rows {
		if row.city != "" {
			counts[row.city]++
			totals[row.city] += row.cents
		}
	}
	// result 保存兼容元字段的城市输出。
	result := make([]analyticsapp.CityRecord, 0, len(counts))
	// city、count 是当前城市名称及订单数量。
	for city, count := range counts {
		result = append(result, analyticsapp.CityRecord{City: city, Count: count, Amount: float64(totals[city]) / 100})
	}
	sort.Slice(result, func( /* i、j 是待比较城市的位置。 */ i, j int) bool {
		if result[i].Count == result[j].Count {
			return result[i].City < result[j].City
		}
		return result[i].Count > result[j].Count
	})
	if len(result) > 50 {
		result = result[:50]
	}
	return result, nil
}

// itemAmounts 按 filter 的有效订单以整数分累计商品金额，最多返回二十种商品。
func (r *AnalyticsRepository) itemAmounts(ctx context.Context, filter analyticsapp.Filter) ([]analyticsapp.ItemRecord, error) {
	// rows、err 保存有效逐单查询结果与错误。
	rows, err := r.amountRows(ctx, filter)
	if err != nil {
		return nil, err
	}
	// counts、totals 分别保存商品订单数与整数分总额。
	counts, totals := make(map[string]int), make(map[string]int64)
	// row 是当前商品累计的有效订单，空商品不参与。
	for _, row := range rows {
		if row.item != "" {
			counts[row.item]++
			totals[row.item] += row.cents
		}
	}
	// result 保存兼容元字段的商品输出。
	result := make([]analyticsapp.ItemRecord, 0, len(counts))
	// item、count 是当前商品标识及订单数量。
	for item, count := range counts {
		result = append(result, analyticsapp.ItemRecord{ItemID: item, Count: count, TotalAmount: float64(totals[item]) / 100, AvgAmount: float64(totals[item]) / float64(count) / 100})
	}
	sort.Slice(result, func( /* i、j 是待比较商品的位置。 */ i, j int) bool {
		if result[i].Count == result[j].Count {
			return result[i].ItemID < result[j].ItemID
		}
		return result[i].Count > result[j].Count
	})
	if len(result) > 20 {
		result = result[:20]
	}
	return result, nil
}

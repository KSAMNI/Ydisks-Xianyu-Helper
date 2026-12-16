package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// OrderRow 订单列表展示行（含 item_title）。
type OrderRow struct {
	OrderID       string
	ItemID        string
	ItemTitle     string
	ItemDetail    string
	BuyerID       string
	SpecName      string
	SpecValue     string
	Quantity      string
	Amount        string
	OrderStatus   string
	CookieID      string
	IsBargain     int
	SystemShipped bool
	ReceiverName  string
	ReceiverPhone string
	ReceiverAddr  string
	ReceiverCity  string
	CreatedAt     string
	UpdatedAt     string
}

// OrderListFilter 是订单列表分页查询条件。
type OrderListFilter struct {
	// UserID 是当前用户标识，订单通过账号归属隔离到该用户。
	UserID int64
	// CookieID 为空时不限账号，否则只返回该账号的订单。
	CookieID string
	// Status 为空或 all 时不限状态，否则按规范化状态集合过滤。
	Status string
	// Search 是大小写不敏感的搜索词，覆盖订单号、商品、买家、收货人、已发卡密内容与买家备注。
	Search string
	// BuyerID 为空时不限买家，否则精确匹配买家标识，供聊天窗口查询指定买家订单。
	BuyerID string
	// Limit 是单页记录数上限，小于等于零时取 20。
	Limit int
	// Offset 是分页偏移，负数按 0 处理。
	Offset int
}

// ListForUser 按用户隔离分页查询订单，并带出商品标题/详情；搜索同时覆盖已发卡密内容与买家备注。
func (o *Orders) ListForUser(ctx context.Context, f OrderListFilter) ([]OrderRow, int, error) {
	if f.Limit <= 0 {
		f.Limit = 20
	}
	// where 保存按 AND 连接的筛选片段，首项固定为用户归属与未删除。
	where := []string{"c.user_id=?", "o.deleted_at IS NULL"}
	// args 保存与 where 片段一一对应的绑定参数，首项为当前用户标识。
	args := []any{f.UserID}
	if f.CookieID != "" {
		where = append(where, "o.cookie_id=?")
		args = append(args, f.CookieID)
	}
	// buyerID 是去掉首尾空白的精确买家筛选值，为空表示不限买家。
	if buyerID := strings.TrimSpace(f.BuyerID); buyerID != "" {
		where = append(where, "o.buyer_id=?")
		args = append(args, buyerID)
	}
	if // statuses 是规范化后的订单状态候选集合
	statuses := normalizedStatusCandidates(f.Status); len(statuses) > 0 {
		// placeholders 保存状态 IN 子句的占位符。
		placeholders := make([]string, 0, len(statuses))
		// st 表示当前遍历到的状态候选。
		for _, st := range statuses {
			placeholders = append(placeholders, "?")
			args = append(args, st)
		}
		where = append(where, "o.order_status IN ("+strings.Join(placeholders, ",")+")")
	}
	if // search 是规范化后的搜索词，为空表示不按关键词过滤
	search := strings.TrimSpace(f.Search); search != "" {
		// pattern 是小写转义后的 LIKE 子串模式，由订单、商品、收货人、台账与备注共同复用。
		pattern := likeSubstringPattern(search)
		where = append(where, `(LOWER(o.order_id) LIKE ? ESCAPE '!' OR LOWER(COALESCE(o.item_id,'')) LIKE ? ESCAPE '!'
			OR LOWER(COALESCE(o.buyer_id,'')) LIKE ? ESCAPE '!' OR LOWER(COALESCE(i.item_title,'')) LIKE ? ESCAPE '!'
			OR LOWER(COALESCE(o.receiver_name,'')) LIKE ? ESCAPE '!' OR LOWER(COALESCE(o.receiver_phone,'')) LIKE ? ESCAPE '!'
			OR EXISTS (SELECT 1 FROM card_sale_records csr WHERE csr.user_id=? AND csr.cookie_id=o.cookie_id
				AND csr.order_id=o.order_id AND LOWER(csr.content) LIKE ? ESCAPE '!')
			OR (o.buyer_id<>'' AND EXISTS (SELECT 1 FROM chat_buyer_notes bn WHERE bn.cookie_id=o.cookie_id
				AND bn.buyer_id=o.buyer_id AND LOWER(bn.content) LIKE ? ESCAPE '!')))`)
		for /* bound 是本次搜索需要重复绑定的六类 LIKE 模式个数 */ bound := 0; bound < 6; bound++ {
			args = append(args, pattern)
		}
		// 台账子查询额外绑定当前用户，买家备注子查询再绑定同一 LIKE 模式。
		args = append(args, f.UserID, pattern, pattern)
	}
	// whereSQL 是按 AND 连接的完整 WHERE 片段。
	whereSQL := strings.Join(where, " AND ")

	// total 用于本次流程后续判断的总数
	var total int
	if // err 用于本次流程后续判断的err
	err := o.DB.QueryRowContext(ctx,
		`SELECT COUNT(*)
		   FROM orders o
		   JOIN cookies c ON c.id=o.cookie_id
		   LEFT JOIN item_info i ON i.cookie_id=o.cookie_id AND i.item_id=o.item_id
		  WHERE `+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	// queryArgs 用于本次流程后续判断的查询Args
	queryArgs := append([]any{}, args...)
	queryArgs = append(queryArgs, f.Limit, f.Offset)
	// rows、err 用于本次流程后续判断的rows、err
	rows, err := o.DB.QueryContext(ctx,
		`SELECT o.order_id, o.item_id, COALESCE(i.item_title,''), COALESCE(i.item_detail,''),
		        o.buyer_id, o.spec_name, o.spec_value, o.quantity, o.amount,
		        o.order_status, o.cookie_id, o.is_bargain, o.system_shipped,
		        o.receiver_name, o.receiver_phone, o.receiver_address, o.receiver_city,
		        o.created_at, o.updated_at
		   FROM orders o
		   JOIN cookies c ON c.id=o.cookie_id
		   LEFT JOIN item_info i ON i.cookie_id=o.cookie_id AND i.item_id=o.item_id
		  WHERE `+whereSQL+`
		  ORDER BY o.created_at DESC, o.order_id DESC
		  LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	// out 用于本次流程后续判断的out
	out := []OrderRow{}
	for rows.Next() {
		// r 用于本次流程后续判断的r
		var r OrderRow
		// itemID、itemTitle、itemDetail、buyerID、specName、specValue、qty、amount、receiverName、receiverPhone、receiverAddr、receiverCity 保存商品ID、itemTitle、itemDetail、buyerID、specName、specValue、qty、amount、receiverName、receiverPhone、receiverAddr、receiverCity，供当前处理流程使用
		var itemID, itemTitle, itemDetail, buyerID, specName, specValue, qty, amount, receiverName, receiverPhone, receiverAddr, receiverCity sql.NullString
		// isBargain、sysShipped 用于本次流程后续判断的isBargain、sysShipped
		var isBargain, sysShipped int
		if // err 用于本次流程后续判断的err
		err := rows.Scan(&r.OrderID, &itemID, &itemTitle, &itemDetail, &buyerID, &specName, &specValue, &qty, &amount,
			&r.OrderStatus, &r.CookieID, &isBargain, &sysShipped, &receiverName, &receiverPhone, &receiverAddr,
			&receiverCity, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, 0, err
		}
		r.ItemID = itemID.String
		r.ItemTitle = itemTitle.String
		r.ItemDetail = itemDetail.String
		r.BuyerID = buyerID.String
		r.SpecName = specName.String
		r.SpecValue = specValue.String
		r.Quantity = qty.String
		r.Amount = amount.String
		r.IsBargain = isBargain
		r.SystemShipped = sysShipped != 0
		r.ReceiverName = receiverName.String
		r.ReceiverPhone = receiverPhone.String
		r.ReceiverAddr = receiverAddr.String
		r.ReceiverCity = receiverCity.String
		out = append(out, r)
	}
	return out, total, rows.Err()
}

// normalizedStatusCandidates 封装normalized状态Candidates业务协调。
func normalizedStatusCandidates(status string) []string {
	status = strings.TrimSpace(status)
	if status == "" || status == "all" {
		return nil
	}
	switch NormalizeOrderStatus(status) {
	case "processing":
		return []string{"processing", "1"}
	case "pending_ship":
		return append([]string(nil), pendingShipStatuses...)
	case "shipped":
		return []string{"shipped", "3"}
	case "completed":
		return []string{"completed", "4", "11"}
	case "refunding":
		return []string{"refunding", "5", "7", "9"}
	case "cancelled":
		return []string{"cancelled", "6", "8", "10", "12"}
	case "unknown":
		return []string{status}
	default:
		return []string{status}
	}
}

// ByCookie 取某账号的订单（limit 上限）。
func (o *Orders) ByCookie(ctx context.Context, cookieID string, limit int) ([]OrderRow, error) {
	if limit <= 0 {
		limit = 1000
	}
	return o.ByCookiePage(ctx, cookieID, limit, 0)
}

// FindLatestPendingByChat 按账号和会话查找最近一笔待发货订单，供简化系统消息补回订单号及商品事实。
// buyerID、itemID 非空时同时作为串单防线；多个候选按最近更新时间和订单号稳定选择。
func (o *Orders) FindLatestPendingByChat(ctx context.Context, cookieID, chatID, buyerID, itemID string) (*Order, error) {
	return o.findPendingByChat(ctx, cookieID, chatID, buyerID, itemID, false)
}

// FindUniquePendingByChat 仅当账号 cookieID 的会话 chatID 在 buyerID、itemID 约束下恰有一笔待发货订单时返回事实。
// ctx 控制查询；无候选或多候选均返回 nil，禁止未知角色事件按最近更新时间猜测订单；数据库失败返回错误。
func (o *Orders) FindUniquePendingByChat(ctx context.Context, cookieID, chatID, buyerID, itemID string) (*Order, error) {
	return o.findPendingByChat(ctx, cookieID, chatID, buyerID, itemID, true)
}

// CountPendingByChat 统计账号 cookieID 的会话 chatID 在 buyerID、itemID 约束下的待发货订单候选数量。
// 与 FindUniquePendingByChat 使用完全一致的筛选条件，供未知角色事件区分“没有候选”和“同会话多候选”。
// ctx 控制查询取消；返回候选数量和数据库错误，数量大于 1 表示不能唯一关联。
func (o *Orders) CountPendingByChat(ctx context.Context, cookieID, chatID, buyerID, itemID string) (int, error) {
	// accountID 是经过空白清理的账号标识，限制订单归属范围。
	accountID := strings.TrimSpace(cookieID)
	// sessionID 是去除协议后缀的会话标识，兼容订单表历史存储格式。
	sessionID := strings.TrimSpace(strings.TrimSuffix(chatID, "@goofish"))
	if accountID == "" || sessionID == "" {
		return 0, nil
	}
	// where 保存与 findPendingByChat 完全一致的跨数据库订单筛选条件。
	where := []string{"cookie_id=?", "chat_id=?", "deleted_at IS NULL", "order_status IN (?,?,?,?,?,?)"}
	// args 保存 where 条件对应的绑定参数，状态集合覆盖本地和参考项目的待发货别名。
	args := []any{accountID, sessionID, "pending_ship", "paid", "2", "pending_delivery", "partial_success", "partial_pending_finalize"}
	// normalizedBuyerID 是去除协议后缀的买家标识，用于兼容裸值和带后缀值。
	if normalizedBuyerID := strings.TrimSuffix(strings.TrimSpace(buyerID), "@goofish"); normalizedBuyerID != "" {
		where = append(where, "buyer_id IN (?,?)")
		args = append(args, normalizedBuyerID, normalizedBuyerID+"@goofish")
	}
	// productID 是可选的商品约束，防止同一会话内跨商品串单。
	if productID := strings.TrimSpace(itemID); productID != "" {
		where = append(where, "item_id=?")
		args = append(args, productID)
	}
	// count 是符合全部条件的待发货候选数量。
	var count int
	// err 保存候选计数查询错误；失败必须阻止调用方按“无候选”归类。
	err := o.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM orders WHERE `+strings.Join(where, " AND "), args...).Scan(&count)
	if err != nil {
		return 0, err
	}
	return count, nil
}

// findPendingByChat 共用账号和可选身份条件；requireUnique 为 true 时必须唯一匹配，否则保留显式卖家事件的旧最近订单策略。
// o 提供订单存储，ctx 控制查询，cookieID、chatID、buyerID、itemID 限定事实范围；返回匹配订单或数据库错误。
func (o *Orders) findPendingByChat(ctx context.Context, cookieID, chatID, buyerID, itemID string, requireUnique bool) (*Order, error) {
	// accountID 是经过空白清理的账号标识，限制订单归属范围。
	accountID := strings.TrimSpace(cookieID)
	// sessionID 是去除协议后缀的会话标识，兼容订单表历史存储格式。
	sessionID := strings.TrimSpace(strings.TrimSuffix(chatID, "@goofish"))
	if accountID == "" || sessionID == "" {
		return nil, nil
	}
	// where 保存跨数据库通用的订单筛选条件。
	where := []string{"cookie_id=?", "chat_id=?", "deleted_at IS NULL", "order_status IN (?,?,?,?)"}
	// args 保存 where 条件对应的绑定参数，状态集合与兜底扫描共用 pendingShipStatuses。
	args := []any{accountID, sessionID}
	// status 是待发货存量取值之一，与兜底扫描共用同一定义。
	for _, status := range pendingShipStatuses {
		args = append(args, status)
	}
	// normalizedBuyerID 是去除协议后缀的买家标识，用于兼容裸值和带后缀值。
	if normalizedBuyerID := strings.TrimSuffix(strings.TrimSpace(buyerID), "@goofish"); normalizedBuyerID != "" {
		where = append(where, "buyer_id IN (?,?)")
		args = append(args, normalizedBuyerID, normalizedBuyerID+"@goofish")
	}
	// productID 是可选的商品约束，防止同一会话内跨商品串单。
	if productID := strings.TrimSpace(itemID); productID != "" {
		where = append(where, "item_id=?")
		args = append(args, productID)
	}
	// orderID 保存通过唯一性或历史兼容选择策略查到的订单标识。
	var orderID string
	// query 保存按更新时间和订单号倒序选择候选订单的 SQL。
	query := `SELECT order_id FROM orders WHERE ` + strings.Join(where, " AND ") + ` ORDER BY updated_at DESC, order_id DESC LIMIT 1`
	if requireUnique {
		// 聚合只在恰有一行时返回标识；MIN 不承担择近或猜测语义，三种数据库均支持此查询。
		query = `SELECT MIN(order_id) FROM orders WHERE ` + strings.Join(where, " AND ") + ` HAVING COUNT(*)=1`
	}
	// err 保存候选订单查询或扫描错误。
	if err := o.DB.QueryRowContext(ctx, query, args...).Scan(&orderID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return o.Get(ctx, orderID)
}

// FindRecentByChat 按账号和会话查找 since 之后更新过的最近一笔订单，不限订单状态。
// 供只含会话标识的简化系统消息识别“同一会话里已被完整事件处理（如已发货）的订单”；
// buyerID、itemID 为空时不作为条件，非空时必须一致，避免同会话跨商品串单。since 按 UTC 比较，与 updated_at 的存储口径一致。
func (o *Orders) FindRecentByChat(ctx context.Context, cookieID, chatID, buyerID, itemID string, since time.Time) (*Order, error) {
	// accountID 是经过空白清理的账号标识，限制订单归属范围。
	accountID := strings.TrimSpace(cookieID)
	// sessionID 是去除协议后缀的会话标识，兼容订单表历史存储格式。
	sessionID := strings.TrimSpace(strings.TrimSuffix(chatID, "@goofish"))
	if accountID == "" || sessionID == "" {
		return nil, nil
	}
	// where 保存跨数据库通用的订单筛选条件；updated_at 使用 UTC 文本，与其他按时间截断的查询口径一致。
	where := []string{"cookie_id=?", "chat_id=?", "deleted_at IS NULL", "updated_at>=?"}
	// args 保存 where 条件对应的绑定参数。
	args := []any{accountID, sessionID, since.UTC().Format("2006-01-02 15:04:05")}
	// normalizedBuyerID 是去除协议后缀的买家标识，用于兼容裸值和带后缀值。
	if normalizedBuyerID := strings.TrimSuffix(strings.TrimSpace(buyerID), "@goofish"); normalizedBuyerID != "" {
		where = append(where, "buyer_id IN (?,?)")
		args = append(args, normalizedBuyerID, normalizedBuyerID+"@goofish")
	}
	// productID 是可选的商品约束，防止同一会话内跨商品串单。
	if productID := strings.TrimSpace(itemID); productID != "" {
		where = append(where, "item_id=?")
		args = append(args, productID)
	}
	// orderID 保存查询出的最近订单业务标识。
	var orderID string
	// query 保存按更新时间和订单号倒序选择候选订单的 SQL。
	query := `SELECT order_id FROM orders WHERE ` + strings.Join(where, " AND ") + ` ORDER BY updated_at DESC, order_id DESC LIMIT 1`
	// err 保存候选订单查询或扫描错误。
	if err := o.DB.QueryRowContext(ctx, query, args...).Scan(&orderID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return o.Get(ctx, orderID)
}

// ByCookiePage 分页读取账号订单，供需要完整扫描的后台任务使用。
func (o *Orders) ByCookiePage(ctx context.Context, cookieID string, limit, offset int) ([]OrderRow, error) {
	if limit <= 0 {
		limit = 500
	}
	if offset < 0 {
		offset = 0
	}
	// rows、err 用于本次流程后续判断的rows、err
	rows, err := o.DB.QueryContext(ctx,
		`SELECT order_id, item_id, buyer_id, spec_name, spec_value, quantity, amount,
		        order_status, is_bargain, system_shipped, receiver_name, receiver_phone,
		        receiver_address, receiver_city, created_at, updated_at
		 FROM orders WHERE cookie_id=? AND deleted_at IS NULL ORDER BY created_at DESC,order_id DESC LIMIT ? OFFSET ?`, cookieID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanOrderRows(rows, cookieID)
}

// ByCookieCursor 使用 created_at 与 order_id 复合游标扫描账号订单，避免大 OFFSET 的线性跳过成本。
func (o *Orders) ByCookieCursor(ctx context.Context, cookieID string, limit int, afterCreatedAt, afterOrderID string) ([]OrderRow, error) {
	if limit <= 0 {
		limit = 500
	}
	// query 保存按复合游标扫描订单的 SQL。
	query := `SELECT order_id, item_id, buyer_id, spec_name, spec_value, quantity, amount,
		        order_status, is_bargain, system_shipped, receiver_name, receiver_phone,
		        receiver_address, receiver_city, created_at, updated_at
		 FROM orders WHERE cookie_id=? AND deleted_at IS NULL`
	// args 保存游标查询参数。
	args := []any{cookieID}
	if afterCreatedAt != "" || afterOrderID != "" {
		// cursorCreatedAt 将驱动层返回的 RFC3339 时间还原为数据库通用的时间文本格式。
		cursorCreatedAt := normalizeOrderCursorTime(afterCreatedAt)
		query += ` AND (created_at < ? OR (created_at = ? AND order_id < ?))`
		args = append(args, cursorCreatedAt, cursorCreatedAt, afterOrderID)
	}
	query += ` ORDER BY created_at DESC,order_id DESC LIMIT ?`
	args = append(args, limit)
	// rows、err 保存游标查询结果及错误。
	rows, err := o.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanOrderRows(rows, cookieID)
}

// normalizeOrderCursorTime 将订单行时间转换为跨数据库可比较的 UTC 文本。
func normalizeOrderCursorTime(value string) string {
	// parsed 表示驱动层返回的标准时间值。
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err == nil {
		return parsed.UTC().Format("2006-01-02 15:04:05.999999999")
	}
	return strings.Replace(strings.TrimSuffix(value, "Z"), "T", " ", 1)
}

// scanOrderRows 将订单查询行转换为统一的订单列表模型。
func scanOrderRows(rows *sql.Rows, cookieID string) ([]OrderRow, error) {
	// out 用于本次流程后续判断的out
	var out []OrderRow
	for rows.Next() {
		// r 用于本次流程后续判断的r
		var r OrderRow
		// itemID、buyerID、specName、specValue、qty、amount、receiverName、receiverPhone、receiverAddr、receiverCity 保存商品ID、buyerID、specName、specValue、qty、amount、receiverName、receiverPhone、receiverAddr、receiverCity，供当前处理流程使用
		var itemID, buyerID, specName, specValue, qty, amount, receiverName, receiverPhone, receiverAddr, receiverCity sql.NullString
		// isBargain、sysShipped 用于本次流程后续判断的isBargain、sysShipped
		var isBargain, sysShipped int
		if // err 用于本次流程后续判断的err
		err := rows.Scan(&r.OrderID, &itemID, &buyerID, &specName, &specValue, &qty, &amount,
			&r.OrderStatus, &isBargain, &sysShipped, &receiverName, &receiverPhone, &receiverAddr,
			&receiverCity, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, err
		}
		r.ItemID = itemID.String
		r.BuyerID = buyerID.String
		r.SpecName = specName.String
		r.SpecValue = specValue.String
		r.Quantity = qty.String
		r.Amount = amount.String
		r.IsBargain = isBargain
		r.SystemShipped = sysShipped != 0
		r.ReceiverName = receiverName.String
		r.ReceiverPhone = receiverPhone.String
		r.ReceiverAddr = receiverAddr.String
		r.ReceiverCity = receiverCity.String
		r.CookieID = cookieID
		out = append(out, r)
	}
	return out, rows.Err()
}

// SoftDeleteMissingForCookie 将本次完整卖家订单同步中未出现的本地订单逻辑删除。
// activeIDs 为空表示线上已确认没有任何卖家订单；调用方必须确保同步完整成功后再调用。
// SoftDeleteMissingForCookie 封装SoftDeleteMissingFor登录凭证业务协调。
func (o *Orders) SoftDeleteMissingForCookie(ctx context.Context, cookieID string, activeIDs map[string]struct{}) (int, error) {
	if strings.TrimSpace(cookieID) == "" {
		return 0, errors.New("cookie_id 不能为空")
	}
	// args 保存批量 UPDATE 的参数，首个参数是账号 ID。
	args := []any{cookieID}
	// query 保存批量逻辑删除 SQL。
	query := `UPDATE orders SET deleted_at=CURRENT_TIMESTAMP, updated_at=CURRENT_TIMESTAMP
		WHERE cookie_id=? AND deleted_at IS NULL`
	if len(activeIDs) > 0 {
		// activeOrderIDs 按稳定顺序保存线上仍存在的订单 ID，便于日志和测试复现。
		activeOrderIDs := make([]string, 0, len(activeIDs))
		// orderID 表示当前线上仍存在的订单标识。
		for orderID := range activeIDs {
			activeOrderIDs = append(activeOrderIDs, orderID)
		}
		sort.Strings(activeOrderIDs)
		// placeholders 保存 NOT IN 子句所需的占位符。
		placeholders := make([]string, len(activeOrderIDs))
		// i、orderID 分别表示占位符序号和线上订单标识。
		for i, orderID := range activeOrderIDs {
			placeholders[i] = "?"
			args = append(args, orderID)
		}
		query += ` AND order_id NOT IN (` + strings.Join(placeholders, ",") + `)`
	}
	// result、err 保存批量逻辑删除结果及错误。
	result, err := o.DB.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	// deleted 保存本次批量逻辑删除的订单数量。
	deleted, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	return int(deleted), nil
}

// OrderStatusMap 将数字状态码转换为文本状态。
var OrderStatusMap = map[string]string{
	"paid": "pending_ship", "pending_delivery": "pending_ship",
	"1": "processing", "2": "pending_ship", "3": "shipped", "4": "completed",
	"5": "refunding", "6": "cancelled", "7": "refunding", "8": "cancelled",
	"9": "refunding", "10": "cancelled", "11": "completed", "12": "cancelled",
}

// pendingShipStatuses 是库内可能出现的全部“待发货”存量取值：规范文本、历史 paid、平台数字码 2 与 pending_delivery 别名。
// partial_success、partial_pending_finalize 表示部分发货，没有写入方且不得触发自动发货，故刻意不在此列。
var pendingShipStatuses = []string{"pending_ship", "paid", "2", "pending_delivery"}

// pendingShipStatusSQLList 返回待发货取值的 SQL 字面量列表（含括号），内容全部来自 pendingShipStatuses 常量，不含用户输入。
func pendingShipStatusSQLList() string {
	// quoted 保存逐项加单引号后的取值。
	quoted := make([]string, 0, len(pendingShipStatuses))
	// status 是待发货存量取值之一。
	for _, status := range pendingShipStatuses {
		quoted = append(quoted, "'"+status+"'")
	}
	return "(" + strings.Join(quoted, ",") + ")"
}

// IsPendingShipStatus 判断订单状态（含历史别名与数字码）是否表示付款后待发货。
func IsPendingShipStatus(status string) bool {
	return NormalizeOrderStatus(strings.TrimSpace(status)) == "pending_ship"
}

// NormalizeOrderStatus 数字码归一为文本。
func NormalizeOrderStatus(s string) string {
	if // t、ok 用于本次流程后续判断的t、ok
	t, ok := OrderStatusMap[s]; ok {
		return t
	}
	if s == "" {
		return "unknown"
	}
	return s
}

// AllTitles 取全部 item_id → item_title 映射（订单列表用）。
func (i *Items) AllTitles(ctx context.Context) (map[string]string, error) {
	// rows、err 用于本次流程后续判断的rows、err
	rows, err := i.DB.QueryContext(ctx, `SELECT item_id, item_title FROM item_info`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	// m 用于本次流程后续判断的m
	m := make(map[string]string)
	for rows.Next() {
		// id、title 用于本次流程后续判断的id、title
		var id, title sql.NullString
		if // err 用于本次流程后续判断的err
		err := rows.Scan(&id, &title); err != nil {
			return nil, err
		}
		m[id.String] = title.String
	}
	return m, rows.Err()
}

// 卡券 CRUD 辅助。

// CardFull 卡券完整信息（CRUD 用）。
type CardFull struct {
	// UnitCostCents 是每条卡密的非负单位成本，单位分；售出时进入独立台账快照，不参与规则匹配。
	UnitCostCents int64 `json:"-"`
	// StockAlertThreshold 是库存告急阈值（条）；data 卡密剩余可用行数低于该值时提醒，0 表示关闭。
	StockAlertThreshold int    `json:"stock_alert_threshold"`
	ID                  int64  `json:"id"`
	Name                string `json:"name"`
	Type                string `json:"type"`
	APIConfig           string `json:"api_config"`
	// APIConfigSummary 是脱敏查询路径使用的摘要；数据库层不会把完整模板交给上层。
	APIConfigSummary *CardAPIConfigSummary `json:"-"`
	TextContent      string                `json:"text_content"`
	DataContent      string                `json:"data_content"`
	ImageURL         string                `json:"image_url"`
	// ImagePath 是实际执行账号图片目录内的相对路径，与远程 URL 互斥。
	ImagePath    string `json:"image_path"`
	Description  string `json:"description"`
	Enabled      bool   `json:"enabled"`
	DelaySeconds int    `json:"delay_seconds"`
	IsMultiSpec  bool   `json:"is_multi_spec"`
	SpecName     string `json:"spec_name"`
	SpecValue    string `json:"spec_value"`
	UserID       int64  `json:"user_id"`
}

// ExistsOwned 判断卡密组是否属于指定用户。
func (c *Cards) ExistsOwned(ctx context.Context, cardID, userID int64) (bool, error) {
	// exists 用于本次流程后续判断的exists
	var exists bool
	// err 用于本次流程后续判断的err
	err := c.DB.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM cards WHERE id=? AND user_id=?)`, cardID, userID).Scan(&exists)
	return exists, err
}

// Get 取单个卡券。
func (c *Cards) Get(ctx context.Context, cardID int64) (*CardFull, error) {
	// cf 用于本次流程后续判断的cf
	var cf CardFull
	// enabled、isMultiSpec 用于本次流程后续判断的enabled、isMultiSpec
	var enabled, isMultiSpec int
	// apiCfg、textContent、dataContent、imageURL、specName、specValue、desc 用于本次流程后续判断的apiCfg、textContent、dataContent、imageURL、specName、specValue、desc
	var apiCfg, textContent, dataContent, imageURL, specName, specValue, desc sql.NullString
	// err 用于本次流程后续判断的err
	err := c.DB.QueryRowContext(ctx,
		`SELECT id, name, type, api_config, text_content, data_content, image_url, image_path, description,
		        enabled, delay_seconds, is_multi_spec, spec_name, spec_value, user_id, unit_cost_cents, stock_alert_threshold
		 FROM cards WHERE id=?`, cardID).Scan(
		&cf.ID, &cf.Name, &cf.Type, &apiCfg, &textContent, &dataContent, &imageURL, &cf.ImagePath, &desc,
		&enabled, &cf.DelaySeconds, &isMultiSpec, &specName, &specValue, &cf.UserID, &cf.UnitCostCents, &cf.StockAlertThreshold)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if cf.APIConfig, err = c.decryptAPIConfig(cf.Type, cf.UserID, apiCfg.String); err != nil {
		return nil, err
	}
	cf.TextContent = textContent.String
	cf.DataContent = dataContent.String
	cf.ImageURL = imageURL.String
	cf.Description = desc.String
	cf.Enabled = enabled != 0
	cf.IsMultiSpec = isMultiSpec != 0
	cf.SpecName = specName.String
	cf.SpecValue = specValue.String
	return &cf, nil
}

// AllForUser 取某用户全部卡券。
func (c *Cards) AllForUser(ctx context.Context, userID int64) ([]CardFull, error) {
	// rows、err 用于本次流程后续判断的rows、err
	rows, err := c.DB.QueryContext(ctx,
		`SELECT id, name, type, api_config, text_content, data_content, image_url, image_path, description,
		        enabled, delay_seconds, is_multi_spec, spec_name, spec_value, user_id, unit_cost_cents, stock_alert_threshold
		 FROM cards WHERE user_id=? ORDER BY id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	// out 用于本次流程后续判断的out
	var out []CardFull
	for rows.Next() {
		// cf 用于本次流程后续判断的cf
		var cf CardFull
		// enabled、isMultiSpec 用于本次流程后续判断的enabled、isMultiSpec
		var enabled, isMultiSpec int
		// apiCfg、textContent、dataContent、imageURL、specName、specValue、desc 用于本次流程后续判断的apiCfg、textContent、dataContent、imageURL、specName、specValue、desc
		var apiCfg, textContent, dataContent, imageURL, specName, specValue, desc sql.NullString
		if // err 用于本次流程后续判断的err
		err := rows.Scan(&cf.ID, &cf.Name, &cf.Type, &apiCfg, &textContent, &dataContent, &imageURL, &cf.ImagePath, &desc,
			&enabled, &cf.DelaySeconds, &isMultiSpec, &specName, &specValue, &cf.UserID, &cf.UnitCostCents, &cf.StockAlertThreshold); err != nil {
			return nil, err
		}
		if cf.APIConfig, err = c.decryptAPIConfig(cf.Type, cf.UserID, apiCfg.String); err != nil {
			return nil, err
		}
		cf.TextContent = textContent.String
		cf.DataContent = dataContent.String
		cf.ImageURL = imageURL.String
		cf.Description = desc.String
		cf.Enabled = enabled != 0
		cf.IsMultiSpec = isMultiSpec != 0
		cf.SpecName = specName.String
		cf.SpecValue = specValue.String
		out = append(out, cf)
	}
	return out, rows.Err()
}

// Create 创建卡券，返回新 ID。
func (c *Cards) Create(ctx context.Context, cf *CardFull) (int64, error) {
	if cf.UnitCostCents < 0 {
		return 0, errors.New("单位成本必须是非负整数分")
	}
	if cf.StockAlertThreshold < 0 {
		return 0, errors.New("库存告急阈值必须是非负整数条")
	}
	// apiConfig 保存写入数据库前按用户所有权加密后的 API 请求模板。
	apiConfig, err := c.encryptAPIConfig(cf.Type, cf.UserID, cf.APIConfig)
	if err != nil {
		return 0, err
	}
	return insertReturningID(ctx, c.DB, c.Dialect,
		`INSERT INTO cards (name, type, api_config, text_content, data_content, image_url, image_path, description,
		    enabled, delay_seconds, is_multi_spec, spec_name, spec_value, user_id, unit_cost_cents, stock_alert_threshold)
		 VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		cf.Name, cf.Type, nullable(apiConfig), nullable(cf.TextContent), nullable(cf.DataContent),
		nullable(cf.ImageURL), cf.ImagePath, nullable(cf.Description), boolToInt(cf.Enabled), cf.DelaySeconds,
		boolToInt(cf.IsMultiSpec), nullable(cf.SpecName), nullable(cf.SpecValue), cf.UserID, cf.UnitCostCents, cf.StockAlertThreshold)
}

// Update 更新卡券。
func (c *Cards) Update(ctx context.Context, cf *CardFull) error {
	// err 保存加密或写入错误；无条件更新不关心影响行数。
	_, err := c.updateCard(ctx, cf, "")
	return err
}

// UpdateIfDataUnchanged 仅当数据库中仍是 data 卡且库存正文等于 expectedData 时整体更新卡券。
// expectedData 是编辑者打开弹窗时看到的库存快照；自动发货在此期间消费过库存时返回 false 且不写入，
// 防止旧快照把已发出的卡密写回库存造成重复发货。
func (c *Cards) UpdateIfDataUnchanged(ctx context.Context, cf *CardFull, expectedData string) (bool, error) {
	// guard 保存附加在 WHERE 中的库存快照比较条件，NULL 与空库存视为相同。
	guard := " AND type='data' AND COALESCE(data_content,'')=?"
	return c.updateCard(ctx, cf, guard, expectedData)
}

// updateCard 加密 API 模板后写入卡券全部可编辑字段；guard 为空时无条件更新，否则附加到 WHERE 条件。
// guardArgs 是 guard 中占位符对应的参数；返回值表示是否有行被更新。
func (c *Cards) updateCard(ctx context.Context, cf *CardFull, guard string, guardArgs ...any) (bool, error) {
	if cf.UnitCostCents < 0 {
		return false, errors.New("单位成本必须是非负整数分")
	}
	if cf.StockAlertThreshold < 0 {
		return false, errors.New("库存告急阈值必须是非负整数条")
	}
	// apiConfig 保存更新写入数据库前按用户所有权加密的 API 请求模板。
	apiConfig, err := c.encryptAPIConfig(cf.Type, cf.UserID, cf.APIConfig)
	if err != nil {
		return false, err
	}
	// args 保存 SET 字段、主键和可选守卫条件的参数，顺序与 SQL 占位符一致。
	args := []any{cf.Name, cf.Type, nullable(apiConfig), nullable(cf.TextContent), nullable(cf.DataContent),
		nullable(cf.ImageURL), cf.ImagePath, nullable(cf.Description), boolToInt(cf.Enabled), cf.DelaySeconds,
		boolToInt(cf.IsMultiSpec), nullable(cf.SpecName), nullable(cf.SpecValue), cf.UnitCostCents, cf.StockAlertThreshold, cf.ID}
	args = append(args, guardArgs...)
	// result 保存更新语句的执行结果，用于判断守卫条件是否命中。
	result, err := c.DB.ExecContext(ctx,
		`UPDATE cards SET name=?, type=?, api_config=?, text_content=?, data_content=?, image_url=?, image_path=?,
		    description=?, enabled=?, delay_seconds=?, is_multi_spec=?, spec_name=?, spec_value=?, unit_cost_cents=?, stock_alert_threshold=?, updated_at=CURRENT_TIMESTAMP
		 WHERE id=?`+guard, args...)
	if err != nil {
		return false, err
	}
	// affected 保存匹配守卫条件的行数；MySQL 连接已启用 clientFoundRows，三种方言均按匹配行计数。
	affected, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

// UpdateDataMetadata 只更新 data 卡券的元数据，避免覆盖自动发货并发消费后的库存正文。
func (c *Cards) UpdateDataMetadata(ctx context.Context, cf *CardFull) error {
	if cf.UnitCostCents < 0 {
		return errors.New("单位成本必须是非负整数分")
	}
	if cf.StockAlertThreshold < 0 {
		return errors.New("库存告急阈值必须是非负整数条")
	}
	// err 保存元数据更新的数据库错误。
	_, err := c.DB.ExecContext(ctx, `UPDATE cards SET name=?,type=?,description=?,enabled=?,delay_seconds=?,is_multi_spec=?,spec_name=?,spec_value=?,unit_cost_cents=?,stock_alert_threshold=?,updated_at=CURRENT_TIMESTAMP WHERE id=? AND type='data'`, cf.Name, cf.Type, nullable(cf.Description), boolToInt(cf.Enabled), cf.DelaySeconds, boolToInt(cf.IsMultiSpec), nullable(cf.SpecName), nullable(cf.SpecValue), cf.UnitCostCents, cf.StockAlertThreshold, cf.ID)
	return err
}

// encryptAPIConfig 仅对 API 卡券的完整请求模板做静态加密，其他卡券类型保持原有存储语义。
func (c *Cards) encryptAPIConfig(cardType string, userID int64, value string) (string, error) {
	if strings.ToLower(strings.TrimSpace(cardType)) != "api" || strings.TrimSpace(value) == "" {
		return value, nil
	}
	return c.codec.encrypt(cardAPIConfigScope, fmt.Sprint(userID), value)
}

// decryptAPIConfig 读取完整 API 卡券配置；数据库密钥错误时拒绝继续执行自动化。
func (c *Cards) decryptAPIConfig(cardType string, userID int64, value string) (string, error) {
	if strings.ToLower(strings.TrimSpace(cardType)) != "api" || strings.TrimSpace(value) == "" {
		return value, nil
	}
	return c.codec.decrypt(cardAPIConfigScope, fmt.Sprint(userID), value)
}

// Delete 删除卡券，并尽力清理该卡密组的库存告急提醒状态。
func (c *Cards) Delete(ctx context.Context, cardID int64) error {
	// err 保存删除卡密组行的数据库错误。
	if _, err := c.DB.ExecContext(ctx, `DELETE FROM cards WHERE id=?`, cardID); err != nil {
		return err
	}
	// 状态清理失败不影响删除结果：三种方言的主键都不复用，残留状态不会命中新卡密组。
	_, _ = c.DB.ExecContext(ctx, `DELETE FROM card_stock_alerts WHERE card_id=?`, cardID)
	return nil
}

// nullable 封装nullable业务协调。
func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

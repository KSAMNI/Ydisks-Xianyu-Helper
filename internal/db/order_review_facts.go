package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// 评价事实的识别结果取值；调用方不得写入其它值。
const (
	// ReviewFactOutcomeRecorded 表示该评价卡片已被自动化识别并进入评价分支。
	ReviewFactOutcomeRecorded = "recorded"
	// ReviewFactOutcomeUnrecognized 表示卡片确认为评价类但缺少业务键或角色证据，未被自动化采用。
	ReviewFactOutcomeUnrecognized = "unrecognized"
)

// 评价事实来源取值；只用于诊断，不参与业务判定。
const (
	// ReviewFactSourceWS 表示事实来自实时 WebSocket 系统卡片。
	ReviewFactSourceWS = "ws"
	// ReviewFactSourceHistory 表示事实来自平台会话历史回灌。
	ReviewFactSourceHistory = "history"
	// ReviewFactSourceManual 表示用户明确补发赠品的操作记录，不证明平台买家已评价。
	ReviewFactSourceManual = "manual"
)

// OrderReviewFact 是一条评价系统卡片的分类事实，用于事后复盘“谁完成了评价”。
// 该结构不含 Cookie、Token、密码或卡密正文，可以安全写入数据库和诊断日志。
type OrderReviewFact struct {
	// CookieID 是收到该卡片的账号标识。
	CookieID string
	// OrderID 是卡片指向的平台订单号；无法解析时为空。
	OrderID string
	// ItemID 是卡片指向的商品标识；无法解析时为空。
	ItemID string
	// ChatID 是卡片所属会话标识；无法解析时为空。
	ChatID string
	// BuyerID 是卡片携带的买家平台标识；无法解析时为空。
	BuyerID string
	// StageKey 是命中的平台评价业务键，例如 BUYER_RATE_SELLER。
	StageKey string
	// StageCode 是业务键前的平台阶段码，例如 10、11、12、20。
	StageCode string
	// Actor 是完成评价的一方：buyer、seller、both 或空字符串（无法区分）。
	Actor string
	// ConfirmWithReceipt 表示该卡片是买家确认收货卡片；它只证明订单完成，不证明买家已完成评价。
	ConfirmWithReceipt bool
	// Outcome 是识别结果，取 ReviewFactOutcome* 常量。
	Outcome string
	// Reason 是未识别或降级原因码；已正常识别时为空。
	Reason string
	// FactKey 是跨重启稳定的去重键，由业务键与订单等事实摘要生成，不含凭证。
	FactKey string
	// OccurredAt 是事件时间的 RFC3339 UTC 文本；空值时按写入时间补齐。
	OccurredAt string
	// Source 是事实来源，取 ReviewFactSource* 常量。
	Source string
}

// OrderReviewFacts 是评价事实仓储；只做幂等追加，不修改历史结论。
type OrderReviewFacts struct {
	// DB 是仓储使用的数据库连接池。
	DB *sql.DB
	// Dialect 决定冲突忽略与占位符的方言差异。
	Dialect Dialect
}

// Record 幂等写入一条评价事实。
// ctx 控制写入生命周期；fact 中的 CookieID 与 FactKey 必填，其余字段允许为空。
// 返回 inserted 表示本次是否首次写入该事实；重复写入同一事实返回 false 且不覆盖既有结论。
func (r *OrderReviewFacts) Record(ctx context.Context, fact OrderReviewFact) (bool, error) {
	if r == nil || r.DB == nil {
		return false, errors.New("评价事实存储未初始化")
	}
	fact.CookieID = strings.TrimSpace(fact.CookieID)
	fact.FactKey = strings.TrimSpace(fact.FactKey)
	if fact.CookieID == "" || fact.FactKey == "" {
		return false, errors.New("评价事实缺少账号或去重键")
	}
	switch fact.Outcome {
	case ReviewFactOutcomeRecorded, ReviewFactOutcomeUnrecognized:
	default:
		return false, fmt.Errorf("评价事实识别结果非法: %q", fact.Outcome)
	}
	switch fact.Source {
	case ReviewFactSourceWS, ReviewFactSourceHistory, ReviewFactSourceManual:
	default:
		return false, fmt.Errorf("评价事实来源非法: %q", fact.Source)
	}
	if strings.TrimSpace(fact.OccurredAt) == "" {
		fact.OccurredAt = time.Now().UTC().Format(time.RFC3339Nano)
	}
	// confirm 是数据库整型列使用的布尔表示。
	confirm := 0
	if fact.ConfirmWithReceipt {
		confirm = 1
	}
	// query 保存带方言冲突忽略的幂等插入语句，列顺序在三方言中保持一致。
	query := dialectInsertIgnorePrefix(r.Dialect) + ` INTO order_review_facts
		(cookie_id,order_id,item_id,chat_id,buyer_id,stage_key,stage_code,actor,confirm_with_receipt,outcome,reason,fact_key,occurred_at,source,created_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)` + dialectInsertIgnore(r.Dialect, []string{"cookie_id", "fact_key"})
	// res、err 保存插入结果与执行错误，用于判断是否首次写入。
	res, err := r.DB.ExecContext(ctx, query, fact.CookieID, strings.TrimSpace(fact.OrderID), strings.TrimSpace(fact.ItemID),
		strings.TrimSpace(fact.ChatID), strings.TrimSpace(fact.BuyerID), strings.TrimSpace(fact.StageKey),
		strings.TrimSpace(fact.StageCode), strings.TrimSpace(fact.Actor), confirm, fact.Outcome,
		strings.TrimSpace(fact.Reason), fact.FactKey, fact.OccurredAt, fact.Source, time.Now().UTC().Unix())
	if err != nil {
		return false, fmt.Errorf("保存评价事实: %w", err)
	}
	// affected 是本次插入影响的行数；冲突忽略时为 0。
	affected, affectedErr := res.RowsAffected()
	if affectedErr != nil {
		return false, nil
	}
	return affected > 0, nil
}

// ListByOrder 读取指定账号与订单的评价事实，按发生时间升序返回。
// ctx 控制查询生命周期；cookieID 与 orderID 必须非空，避免跨账号或全表扫描。
func (r *OrderReviewFacts) ListByOrder(ctx context.Context, cookieID, orderID string) ([]OrderReviewFact, error) {
	if r == nil || r.DB == nil {
		return nil, errors.New("评价事实存储未初始化")
	}
	// account、order 是去除空白后的查询条件。
	account, order := strings.TrimSpace(cookieID), strings.TrimSpace(orderID)
	if account == "" || order == "" {
		return nil, errors.New("评价事实查询缺少账号或订单号")
	}
	// rows、err 保存查询游标与错误。
	rows, err := r.DB.QueryContext(ctx, `SELECT cookie_id,order_id,item_id,chat_id,buyer_id,stage_key,stage_code,actor,
		confirm_with_receipt,outcome,reason,fact_key,occurred_at,source
		FROM order_review_facts WHERE cookie_id=? AND order_id=? ORDER BY occurred_at ASC, id ASC`, account, order)
	if err != nil {
		return nil, fmt.Errorf("读取评价事实: %w", err)
	}
	defer rows.Close()
	// facts 是查询结果集合，保持按发生时间升序。
	facts := []OrderReviewFact{}
	for rows.Next() {
		// fact 是当前行读取到的评价事实。
		var fact OrderReviewFact
		// confirm 是整型列读出的确认收货标记。
		var confirm int
		// scanErr 保存当前行字段映射错误；任何一列读取失败都必须返回错误而不是返回不完整事实。
		if scanErr := rows.Scan(&fact.CookieID, &fact.OrderID, &fact.ItemID, &fact.ChatID, &fact.BuyerID,
			&fact.StageKey, &fact.StageCode, &fact.Actor, &confirm, &fact.Outcome, &fact.Reason,
			&fact.FactKey, &fact.OccurredAt, &fact.Source); scanErr != nil {
			return nil, fmt.Errorf("读取评价事实行: %w", scanErr)
		}
		fact.ConfirmWithReceipt = confirm != 0
		facts = append(facts, fact)
	}
	// rowsErr 保存游标遍历完成后的最终错误；非空说明结果集不完整。
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, fmt.Errorf("遍历评价事实: %w", rowsErr)
	}
	return facts, nil
}

package db

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// CardStockAlert 描述一次卡密组库存告急评估的结果，供自动化在发货成功后决定是否发送库存告急通知。
type CardStockAlert struct {
	// CardID 是被评估的卡密组标识。
	CardID int64
	// CardName 是卡密组当前名称，用于通知展示。
	CardName string
	// Remaining 是剩余可用卡密行数（非空行），只返回数量，不携带任何卡密正文。
	Remaining int64
	// Threshold 是卡密组配置的告急阈值（条）；0 表示关闭提醒。
	Threshold int64
	// Alerted 为 true 表示本轮跌破阈值刚刚进入告急状态，调用方应发送一次通知。
	Alerted bool
	// Sequence 是进入告急状态时递增的告警序号，用于生成稳定的通知幂等键；Alerted 为 false 时为零。
	Sequence int64
}

// EvaluateStockAlert 评估卡密组当前剩余库存是否低于配置阈值，并维护“跌破只提醒一次、补货后重新武装”的状态。
// ctx 控制数据库查询与状态更新；返回值只包含数量与阈值，不含卡密正文；卡密组不存在时返回 ErrNotFound。
func (c *Cards) EvaluateStockAlert(ctx context.Context, cardID int64) (CardStockAlert, error) {
	if c == nil || c.DB == nil {
		return CardStockAlert{}, errors.New("卡密库存仓储未初始化")
	}
	// result 保存本次评估的默认结果，CardID 始终回填以便调用方定位。
	result := CardStockAlert{CardID: cardID}
	// dataContent、cardType、name、threshold 保存卡密组的库存正文、类型、名称和告警阈值。
	var dataContent, cardType, name sql.NullString
	// threshold 保存卡密组配置的告急阈值（条），历史数据为 0 表示关闭。
	var threshold sql.NullInt64
	// scanErr 保存读取卡密组库存快照的数据库错误。
	scanErr := c.DB.QueryRowContext(ctx, `SELECT name, type, data_content, stock_alert_threshold FROM cards WHERE id=?`, cardID).Scan(&name, &cardType, &dataContent, &threshold)
	if scanErr != nil {
		if errors.Is(scanErr, sql.ErrNoRows) {
			return CardStockAlert{}, ErrNotFound
		}
		return CardStockAlert{}, scanErr
	}
	result.CardName = name.String
	result.Threshold = threshold.Int64
	// 只有启用了告急阈值的 data 卡密组才统计剩余行数；其他类型或关闭提醒时只需要重新武装状态。
	if cardType.String == "data" && result.Threshold > 0 {
		result.Remaining = countCardStockLines(dataContent.String)
	}
	// shouldAlert 表示当前库存已跌破阈值；严格小于阈值才告急，等于阈值仍视为未跌破。
	shouldAlert := cardType.String == "data" && result.Threshold > 0 && result.Remaining < result.Threshold
	// 状态迁移使用 INSERT IGNORE + 条件 UPDATE 的 CAS 语义，保证并发发货只有一个评估者能拿到本次告警。
	// insertSQL 是按当前方言拼接的“仅插入缺失状态行”语句。
	insertSQL := dialectInsertIgnorePrefix(c.Dialect) + ` INTO card_stock_alerts (card_id, alerted, alert_sequence) VALUES (?, 0, 0)` + dialectInsertIgnore(c.Dialect, []string{"card_id"})
	// insertErr 保存写入卡密组告急状态行的数据库错误；写入失败时评估直接返回错误，不推进告急状态。
	if _, insertErr := c.DB.ExecContext(ctx, insertSQL, cardID); insertErr != nil {
		return CardStockAlert{}, insertErr
	}
	if !shouldAlert {
		// armErr 保存重新武装状态行的数据库错误；库存回到阈值以上或提醒关闭后，下一次跌破可以再次提醒。
		_, armErr := c.DB.ExecContext(ctx, `UPDATE card_stock_alerts SET alerted=0, updated_at=CURRENT_TIMESTAMP WHERE card_id=? AND alerted=1`, cardID)
		return result, armErr
	}
	// res、updateErr 保存条件更新的执行结果与错误；只有从 0 变为 1 的评估者负责通知。
	res, updateErr := c.DB.ExecContext(ctx, `UPDATE card_stock_alerts SET alerted=1, alert_sequence=alert_sequence+1, updated_at=CURRENT_TIMESTAMP WHERE card_id=? AND alerted=0`, cardID)
	if updateErr != nil {
		return CardStockAlert{}, updateErr
	}
	// affected、affectedErr 保存本次条件更新命中的行数及读取错误；未命中说明并发评估已经提醒过本轮告急。
	affected, affectedErr := res.RowsAffected()
	if affectedErr != nil {
		return CardStockAlert{}, affectedErr
	}
	if affected != 1 {
		return result, nil
	}
	// sequence 保存本次进入告急状态后的告警序号，用于生成稳定的通知幂等键。
	var sequence sql.NullInt64
	// seqErr 保存读取当前告警序号的数据库错误；读取失败时不发出通知，避免幂等键不确定。
	if seqErr := c.DB.QueryRowContext(ctx, `SELECT alert_sequence FROM card_stock_alerts WHERE card_id=?`, cardID).Scan(&sequence); seqErr != nil {
		return CardStockAlert{}, seqErr
	}
	result.Alerted = true
	result.Sequence = sequence.Int64
	return result, nil
}

// countCardStockLines 统计 data 卡密正文中的非空卡密行数；只用于计数，不返回或记录任何卡密内容。
func countCardStockLines(dataContent string) int64 {
	// count 保存非空卡密行数量。
	var count int64
	// line 是当前按行拆分出的卡密文本，只判断是否为空，不记录或传播其内容。
	for _, line := range strings.Split(strings.ReplaceAll(dataContent, "\r\n", "\n"), "\n") {
		if strings.TrimSpace(line) != "" {
			count++
		}
	}
	return count
}

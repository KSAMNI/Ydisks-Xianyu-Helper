package db

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// AccountTokenRisk 保存消息 Token 的跨实例风控事实，不含 Cookie 或 Token 明文。
type AccountTokenRisk struct {
	// CookieID 是归属账号标识。
	CookieID string
	// Fails 是成功获取 Token 后累计的连续风控次数。
	Fails int
	// LastFailedAt 是最后失败的 Unix 秒。
	LastFailedAt int64
	// NextTryAt 是允许自动重试的最早 Unix 秒。
	NextTryAt int64
	// HardBlocked 只能由用户明确重启解除。
	HardBlocked bool
}

// AccountTokenRisks 由 Store 持有；唯一账号实例串行写入，用户解除在旧实例停止后执行。
type AccountTokenRisks struct {
	// DB 是 Store 拥有的连接池。
	DB *sql.DB
	// Dialect 决定三方言更新语法。
	Dialect Dialect
}

// Get 使用 ctx 的取消预算查询 cookieID；返回非敏感记录、存在标记和数据库错误。
func (r *AccountTokenRisks) Get(ctx context.Context, cookieID string) (AccountTokenRisk, bool, error) {
	// risk 保存当前账号的阻断事实；hardBlocked 兼容三方言整数布尔。
	risk := AccountTokenRisk{CookieID: cookieID}
	// hardBlocked 是持久化的零或一。
	var hardBlocked int
	// err 区分无记录与读取失败，后者不得视为放行。
	err := r.DB.QueryRowContext(ctx, `SELECT fails, last_failed_at, next_try_at, hard_blocked FROM account_token_risk WHERE cookie_id=?`, cookieID).Scan(&risk.Fails, &risk.LastFailedAt, &risk.NextTryAt, &hardBlocked)
	if errors.Is(err, sql.ErrNoRows) {
		return AccountTokenRisk{}, false, nil
	}
	if err != nil {
		return AccountTokenRisk{}, false, err
	}
	risk.HardBlocked = hardBlocked != 0
	return risk, true, nil
}

// Save 在 ctx 预算内更新 risk；账号不存在时外键拒绝写入，返回持久化错误。
func (r *AccountTokenRisks) Save(ctx context.Context, risk AccountTokenRisk) error {
	if strings.TrimSpace(risk.CookieID) == "" {
		return errors.New("cookie_id 不能为空")
	}
	if risk.Fails < 0 || risk.LastFailedAt < 0 || risk.NextTryAt < 0 {
		return errors.New("风控次数与时间不能为负")
	}
	// hardBlocked 将布尔转换为跨方言整数。
	hardBlocked := 0
	if risk.HardBlocked {
		hardBlocked = 1
	}
	// err 保留写入失败，不能静默清除旧事实。
	_, err := r.DB.ExecContext(ctx, `INSERT INTO account_token_risk (cookie_id, fails, last_failed_at, next_try_at, hard_blocked, updated_at) VALUES (?, ?, ?, ?, ?, CURRENT_TIMESTAMP)`+dialectUpsert(r.Dialect, []string{"cookie_id"}, map[string]string{
		"fails": "excluded.fails", "last_failed_at": "excluded.last_failed_at", "next_try_at": "excluded.next_try_at", "hard_blocked": "excluded.hard_blocked", "updated_at": "CURRENT_TIMESTAMP",
	}), risk.CookieID, risk.Fails, risk.LastFailedAt, risk.NextTryAt, hardBlocked)
	return err
}

// Clear 使用 ctx 预算幂等解除 cookieID 的阻断；返回数据库错误供用户重启路径终止。
func (r *AccountTokenRisks) Clear(ctx context.Context, cookieID string) error {
	// err 是删除失败或取消原因。
	_, err := r.DB.ExecContext(ctx, `DELETE FROM account_token_risk WHERE cookie_id=?`, cookieID)
	return err
}

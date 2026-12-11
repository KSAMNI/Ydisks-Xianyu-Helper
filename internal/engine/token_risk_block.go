package engine

import (
	"context"
	"fmt"
	"math"
	"time"
	"xianyu-go/internal/db"
)

const (
	// tokenRiskCooldown 是首次风控后的禁止自动启动时长。
	tokenRiskCooldown = 30 * time.Minute
	// tokenRiskHardBlockFails 是成功获取 Token 之前允许的连续风控上限。
	tokenRiskHardBlockFails = 2
	// tokenRiskStoreTimeout 是阻断查询与写入的数据库预算。
	tokenRiskStoreTimeout = 3 * time.Second
)

// tokenRiskStore 返回 Store 所有的非敏感阻断仓储；离线测试未装配时返回 nil。
func (a *Account) tokenRiskStore() *db.AccountTokenRisks {
	if a == nil || a.store == nil {
		return nil
	}
	return a.store.TokenRisks
}

// tokenRiskBlockMessage 在 ctx 预算内读取账号事实，以 now 判断冷却；返回展示消息与读取错误，错误必须停止启动。
func (a *Account) tokenRiskBlockMessage(ctx context.Context, now time.Time) (string, error) {
	// risks 是账号唯一运行实例使用的仓储。
	risks := a.tokenRiskStore()
	if risks == nil {
		return "", ctx.Err()
	}
	// readCtx、cancel 限制查询预算并继承账号取消。
	readCtx, cancel := context.WithTimeout(ctx, tokenRiskStoreTimeout)
	defer cancel()
	// risk、found、err 分别是事实、存在标记和读取失败；失败不得放行平台调用。
	risk, found, err := risks.Get(readCtx, a.CookieID)
	if err != nil {
		return "", fmt.Errorf("读取消息 Token 风控阻断失败: %w", err)
	}
	if !found {
		return "", nil
	}
	if risk.HardBlocked {
		return fmt.Sprintf("闲鱼连续 %d 次要求安全验证，已停止自动重连。请完成平台验证后更新 Cookie、扫码登录或重新启用账号", risk.Fails), nil
	}
	// nextTry 是冷却截止时刻。
	nextTry := time.Unix(risk.NextTryAt, 0)
	if now.Before(nextTry) {
		// minutes 向上取整展示剩余分钟，避免时区差异。
		minutes := int(math.Ceil(nextTry.Sub(now).Minutes()))
		return fmt.Sprintf("闲鱼要求安全验证，风控冷却中，约 %d 分钟内不会自动重连。完成验证后可更新 Cookie、扫码登录或重新启用账号", minutes), nil
	}
	return "", nil
}

// recordTokenRiskFailure 使用 ctx 和 now 记录一次失败，唯一运行实例串行调用；返回更新事实与持久化错误。
func (a *Account) recordTokenRiskFailure(ctx context.Context, now time.Time) (db.AccountTokenRisk, error) {
	// risks 未装配时保留离线兼容语义。
	risks := a.tokenRiskStore()
	if risks == nil {
		return db.AccountTokenRisk{}, ctx.Err()
	}
	// storeCtx、cancel 限制读取与写入的总预算。
	storeCtx, cancel := context.WithTimeout(ctx, tokenRiskStoreTimeout)
	defer cancel()
	// risk、err 是旧记录及查询错误，不可用首次记录覆盖不确定的历史计数。
	risk, _, err := risks.Get(storeCtx, a.CookieID)
	if err != nil {
		return db.AccountTokenRisk{}, err
	}
	risk.CookieID = a.CookieID
	if risk.HardBlocked {
		return risk, nil
	}
	risk.Fails++
	risk.LastFailedAt = now.Unix()
	risk.HardBlocked = risk.Fails >= tokenRiskHardBlockFails
	risk.NextTryAt = 0
	if !risk.HardBlocked {
		risk.NextTryAt = now.Add(tokenRiskCooldown).Unix()
	}
	// saveErr 是阻断事实未能持久化的原因。
	if saveErr := risks.Save(storeCtx, risk); saveErr != nil {
		return db.AccountTokenRisk{}, saveErr
	}
	return risk, nil
}

// clearTokenRiskBlock 在 ctx 预算内清除成功获取 Token 前的失败；返回错误防止假称恢复。
func (a *Account) clearTokenRiskBlock(ctx context.Context) error {
	// risks 未装配时兼容离线测试。
	risks := a.tokenRiskStore()
	if risks == nil {
		return ctx.Err()
	}
	// clearCtx、cancel 限制删除预算。
	clearCtx, cancel := context.WithTimeout(ctx, tokenRiskStoreTimeout)
	defer cancel()
	return risks.Clear(clearCtx, a.CookieID)
}

// checkTokenRiskBlock 在 ctx 生命周期内拒绝阻断账号并发布状态，返回数据库错误或可展示的阻断错误。
func (a *Account) checkTokenRiskBlock(ctx context.Context) error {
	// message、err 分别是账号阻断提示与读取错误。
	message, err := a.tokenRiskBlockMessage(ctx, time.Now())
	if err != nil {
		return err
	}
	if message == "" {
		return nil
	}
	a.setRuntimeState(RuntimeVerificationRequired, message)
	return fmt.Errorf("%s", message)
}

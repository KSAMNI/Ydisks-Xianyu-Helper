package automation

import (
	"context"
	"errors"
	"fmt"
	"time"

	"xianyu-go/internal/db"
	"xianyu-go/internal/xianyu/mtop"
)

// accountFlowerClient 是单次求花平台能力；不扩展历史评价测试替身的必需接口。
type accountFlowerClient interface {
	// RequireFlower 为 tradeID 发一次求花卡片，ctx 负责取消及账号节流，cookiesStr 禁止传播出请求作用域。
	RequireFlower(ctx context.Context, cookiesStr, tradeID string) (*mtop.AccountTaskResult, error)
}

// accountFlowerRepository 是求花消费方所需本地事实能力，不读取账号摘要凭证。
type accountFlowerRepository interface {
	// DueAutoFlowerOrderIDs 读取 cookieID 本地确认收货候选，limit 最多五单。
	DueAutoFlowerOrderIDs(ctx context.Context, cookieID string, limit int) ([]string, error)
	// CheckAutoFlowerOrder 重新核验当前归属、状态及 72 小时完成事实，非法事实返回不可执行。
	CheckAutoFlowerOrder(ctx context.Context, cookieID, orderID string) (bool, error)
	// MarkOrderFlowerRequested 写入 cookieID、orderID 的成功事实，缺失或归属改变报错。
	MarkOrderFlowerRequested(ctx context.Context, cookieID, orderID string) error
}

// DueAutoFlowerOrderIDs 将本地候选查询委托给账号任务仓储，ctx 控制查询取消。
func (r storeAccountTaskRepository) DueAutoFlowerOrderIDs(ctx context.Context, cookieID string, limit int) ([]string, error) {
	return r.store.AccountTasks.DueAutoFlowerOrderIDs(ctx, cookieID, limit)
}

// CheckAutoFlowerOrder 在平台动作前委托复核本地订单阶段和归属。
func (r storeAccountTaskRepository) CheckAutoFlowerOrder(ctx context.Context, cookieID, orderID string) (bool, error) {
	return r.store.AccountTasks.CheckAutoFlowerOrder(ctx, cookieID, orderID)
}

// MarkOrderFlowerRequested 委托保存成功事实，调用方不得因写入失败重发卡片。
func (r storeAccountTaskRepository) MarkOrderFlowerRequested(ctx context.Context, cookieID, orderID string) error {
	return r.store.AccountTasks.MarkOrderFlowerRequested(ctx, cookieID, orderID)
}

// runAutoFlower 串行消费 settings 的最多五个本地收货候选；ctx 由账号循环拥有，无额外 goroutine。
// 每单一个逻辑调用，后台 5 秒节流；风控、Session、Token 立即中断批次，同凭证不会定时重放风险批次。
func (c *accountTaskCoordinator) runAutoFlower(ctx context.Context, settings db.AccountTaskSettings) (AccountTaskSummary, error) {
	// summary 是本轮统计，默认关闭时不读取凭证或调用平台。
	summary := AccountTaskSummary{TaskType: TaskAutoFlower}
	if !settings.AutoFlowerEnabled {
		return summary, nil
	}
	// repository 和 capable 表示构造期注入仓储是否具备求花事实能力。
	repository, capable := c.repository.(accountFlowerRepository)
	if !capable {
		return summary, errors.New("求花事实仓储未装配")
	}
	// client 和 clientOK 表示固定账号客户端是否具备求花能力。
	client, clientOK := c.client().(accountFlowerClient)
	if !clientOK {
		return summary, errors.New("求花客户端未装配")
	}
	// fingerprint 和 fingerprintErr 是仅用于风险批次阻断的凭证摘要，不记录到日志。
	fingerprint, fingerprintErr := c.accountCredentialFingerprint(ctx, settings.CookieID)
	if fingerprintErr != nil {
		return summary, fingerprintErr
	}
	// blocked 和 exists 标识本账号上轮风险批次；只有凭证确实变化才解除，绝无冷却定时器。
	if blocked, exists := c.flowerBlocked.Load(settings.CookieID); exists {
		if blocked == fingerprint {
			return summary, nil
		}
		c.flowerBlocked.Delete(settings.CookieID)
	}
	// orders 和 queryErr 是本地 72 小时窗口候选及查询错误。
	orders, queryErr := repository.DueAutoFlowerOrderIDs(ctx, settings.CookieID, 5)
	if queryErr != nil {
		return summary, queryErr
	}
	if len(orders) > 5 {
		orders = orders[:5]
	}
	summary.Found = len(orders)
	if len(orders) == 0 {
		return summary, nil
	}
	// credential 和 openErr 创建整批后台节流 Cookie 会话，由函数返回时释放请求资源。
	credential, openErr := c.openAccountTaskCredentialSession(ctx, settings.CookieID)
	if openErr != nil {
		return summary, openErr
	}
	// orderID 是当前待求花的稳定本地订单号，不含消息或凭证。
	for _, orderID := range orders {
		if ctx.Err() != nil {
			return summary, ctx.Err()
		}
		// allowed 和 allowErr 在每个副作用前复核账号启用、暂停状态。
		allowed, allowErr := c.accountAutomationAllowed(ctx, settings.CookieID)
		if allowErr != nil {
			return summary, allowErr
		}
		if !allowed {
			return summary, nil
		}
		// eligible 和 checkErr 重新核验订单当前归属、状态和完成事实，防止候选读取后状态改变。
		eligible, checkErr := repository.CheckAutoFlowerOrder(ctx, settings.CookieID, orderID)
		if checkErr != nil {
			return summary, checkErr
		}
		if !eligible {
			summary.Skipped++
			continue
		}
		// stopErr 复核持久停用状态，停用订单不领取也不发送。
		if stopErr := c.repository.CheckOrderAutomation(ctx, settings.CookieID, orderID); stopErr != nil {
			if orderAutomationStopped(stopErr) {
				summary.Skipped++
				continue
			}
			return summary, stopErr
		}
		// runKey 是订单级幂等键；失败也永久保留该记录，不使用普通冷却自动重试。
		runKey := "flower:" + settings.CookieID + ":" + orderID
		// claimed 和 claimErr 只允许一个执行者获得卡片发送权；running 在崩溃后不会自动接管。
		claimed, claimErr := c.repository.ClaimRun(ctx, db.AccountTaskRun{RunKey: runKey, CookieID: settings.CookieID, TaskType: TaskAutoFlower, TargetID: orderID}, time.Now().UTC().Unix())
		if claimErr != nil {
			return summary, claimErr
		}
		if !claimed {
			summary.Skipped++
			continue
		}
		// result 和 platformErr 是唯一平台调用结果；取消或网络错误可能已经发送，必须转人工。
		result, platformErr := client.RequireFlower(credential.requestContext, credential.cookieValue, orderID)
		// updated 只在本轮凭证会话使用，禁止出现在错误和通知中。
		updated := ""
		if result != nil {
			updated = result.UpdatedCookies
		}
		// persistCtx 和 persistCancel 保证已取消扫描仍能收口本地事实，最长五秒。
		persistCtx, persistCancel := newAccountTaskCompensationContext(ctx)
		// current 和 persistErr 保存合并后的 Cookie 及持久化错误，不持锁执行外部请求。
		current, persistErr := c.persistTaskCookieSession(persistCtx, settings.CookieID, credential.cookieValue, updated, &credential)
		credential.cookieValue = current
		if persistErr != nil {
			persistCancel()
			return summary, c.quarantineFlowerRun(ctx, settings.CookieID, orderID, runKey, persistErr)
		}
		if platformErr != nil || result == nil || !result.Success {
			summary.Failed++
			if isPlatformBlockErr(platformErr) {
				c.flowerBlocked.Store(settings.CookieID, fingerprint)
			}
			if mtop.IsRequireFlowerRejectedErr(platformErr) {
				// finishErr 收口明确未发送的业务拒绝，不设置重试时间。
				finishErr := c.finishAccountTaskRun(persistCtx, runKey, "failed", 0, 1, db.NoRetryErrorPrefix+": 平台明确拒绝求花", 0)
				persistCancel()
				if finishErr != nil {
					return summary, c.quarantineFlowerRun(ctx, settings.CookieID, orderID, runKey, finishErr)
				}
				continue
			}
			persistCancel()
			return summary, errors.Join(platformErr, c.quarantineFlowerRun(ctx, settings.CookieID, orderID, runKey, errors.New("求花结果未明确确认，需要人工核对")))
		}
		// factErr 是成功事实持久化错误；外部已成功时绝不自动重发。
		factErr := repository.MarkOrderFlowerRequested(persistCtx, settings.CookieID, orderID)
		if factErr != nil {
			persistCancel()
			return summary, c.quarantineFlowerRun(ctx, settings.CookieID, orderID, runKey, factErr)
		}
		// finishErr 是成功运行收口错误，写入失败仍需人工处理通知。
		finishErr := c.finishAccountTaskRun(persistCtx, runKey, "success", 1, 0, "求小红花成功", 0)
		persistCancel()
		if finishErr != nil {
			return summary, c.quarantineFlowerRun(ctx, settings.CookieID, orderID, runKey, finishErr)
		}
		summary.Success++
	}
	return summary, nil
}

// quarantineFlowerRun 将 accountID、orderID、runKey 的未知结果隔离并通知；reason 仅表示本地诊断，不包含凭证。
func (c *accountTaskCoordinator) quarantineFlowerRun(ctx context.Context, accountID, orderID, runKey string, reason error) error {
	// quarantineErr 保留收口失败；通知不改变平台动作结果或重新发送。
	quarantineErr := c.quarantineAccountTaskRun(ctx, runKey, 0, 1, reason)
	if c.notifier != nil {
		// notifier 和 capable 是统一通知器的独立人工处理能力。
		if notifier, capable := c.notifier().(manualInterventionNotifier); capable {
			// notifyCtx 和 cancel 使人工通知在取消扫描后仍可有界入队。
			notifyCtx, cancel := newAccountTaskCompensationContext(ctx)
			defer cancel()
			notifier.NotifyManualIntervention(notifyCtx, TaskAutoFlower, accountID, orderID, "", "", "求小红花", "求花结果或本地事实不确定，禁止自动重发", "", fmt.Sprintf("account-task:%s:needs_review", runKey))
		}
	}
	return quarantineErr
}

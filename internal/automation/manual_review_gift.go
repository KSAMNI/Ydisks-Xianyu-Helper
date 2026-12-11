package automation

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"xianyu-go/internal/db"
)

// ErrReviewGiftAlreadyHandled 表示既有赠品运行已成功、在途、取消或结果未知，不能人工重复发送。
var ErrReviewGiftAlreadyHandled = errors.New("该订单的评价赠品已处理或结果待核对，不会重复发送")

// ErrReviewGiftRetryPending 表示确定失败的赠品由既有恢复任务负责，人工入口不抢占。
var ErrReviewGiftRetryPending = errors.New("上次评价赠品发送失败，系统会按既有恢复规则处理")

// ErrReviewGiftNoRule 表示没有匹配且启用的评价赠品规则。
var ErrReviewGiftNoRule = errors.New("未匹配到启用的评价后发送赠品规则")

// ErrReviewGiftNotEligible 表示当前订单身份、状态或账号不满足人工补发前提。
var ErrReviewGiftNotEligible = errors.New("订单不满足补发评价赠品的条件")

// ManualReviewGiftResult 是明确操作者确认后的本次运行统计，不以查询运行代次推断执行权。
type ManualReviewGiftResult struct {
	// Started 是本次实际取得执行权的规则数。
	Started int
	// Queued 表示本次已取得执行权的赠品包含延迟动作。
	Queued bool
}

// ManualReviewGift 为 c 按操作者确认的 order 补发赠品；ctx 控制本地查询与既有动作生命周期。
// 与平台评价共用 buyer_reviewed:<订单号> 的按规则唯一运行；直接使用既有运行协调器仅绕过评价时间窗。
// 人工事实不修改 buyer_reviewed_at、不伪造平台评价卡，账号停用、整单停用、幂等与未知结果保护全部保留。
func (c *Center) ManualReviewGift(ctx context.Context, order *db.Order) (ManualReviewGiftResult, error) {
	// task、prepareErr 是复核最新订单后得到的人工任务及准入失败原因。
	task, prepareErr := c.prepareManualReviewGiftTask(ctx, order)
	if prepareErr != nil {
		return ManualReviewGiftResult{}, prepareErr
	}
	// rules、matchErr 是本地匹配规则和读取错误，不新增 MTOP 请求。
	rules, matchErr := c.rules.match(ctx, task)
	if matchErr != nil {
		return ManualReviewGiftResult{}, matchErr
	}
	if len(rules) == 0 {
		return ManualReviewGiftResult{}, ErrReviewGiftNoRule
	}
	// result 汇总本次真正取得的运行，不把并发请求先建的运行计入。
	var result ManualReviewGiftResult
	// firstErr 保留第一条确定失败，兼容原自动评价的逐规则处理。
	var firstErr error
	// retrying 表示存在等待恢复的确定失败，不允许人工自动重放。
	retrying := false
	// rule 是当前匹配的启用评价赠品规则。
	for _, rule := range rules {
		// existing、readErr 是同规则同订单既有评价运行，所有未知或终态拒绝重发。
		existing, readErr := c.store.Automation.GetRunByRuleAndTrigger(ctx, rule.ID, buildTriggerKey(task))
		if readErr != nil && !errors.Is(readErr, db.ErrNotFound) {
			return result, readErr
		}
		if existing != nil {
			if existing.Status == "failed" && !existing.ActionStarted && existing.SentCount == 0 {
				retrying = true
			}
			continue
		}
		// factErr 是明确人工事实写入结果，来源必须为 manual，不填写平台阶段码或评价方。
		if _, factErr := c.store.OrderReviewFacts.Record(ctx, db.OrderReviewFact{CookieID: task.AccountID, OrderID: task.OrderID, ItemID: task.ItemID, ChatID: task.ChatID, BuyerID: task.BuyerID, Outcome: db.ReviewFactOutcomeRecorded, Reason: "operator_confirmed_review_gift", Source: "manual", FactKey: "manual_review_gift:" + task.OrderID}); factErr != nil {
			return result, factErr
		}
		// execution、executeErr 是既有协调器原子领取和执行结果；不以事后查询推断本次执行权。
		execution, executeErr := c.runs.executeRuleWithResult(ctx, task, rule)
		if execution.RunID != 0 && execution.Status != ruleExecutionSkipped {
			result.Started++
		}
		if execution.Status == ruleExecutionDeferred {
			result.Queued = true
			continue
		}
		if executeErr != nil && firstErr == nil {
			firstErr = executeErr
		}
	}
	if firstErr != nil {
		return result, firstErr
	}
	if result.Started == 0 {
		if retrying {
			return result, ErrReviewGiftRetryPending
		}
		return result, ErrReviewGiftAlreadyHandled
	}
	return result, nil
}

// prepareManualReviewGiftTask 为 c 重读 order 的当前身份、状态与账号准入；ctx 控制取消。
// 快照跨账号或身份改变时失败关闭，停单查询在任何运行、人工事实或外部动作之前执行。
func (c *Center) prepareManualReviewGiftTask(ctx context.Context, order *db.Order) (Task, error) {
	if c == nil || c.store == nil || c.store.Orders == nil || c.store.Automation == nil || c.store.Cookies == nil || c.store.OrderReviewFacts == nil {
		return Task{}, errors.New("自动化中心未初始化")
	}
	if order == nil || strings.TrimSpace(order.OrderID) == "" || strings.TrimSpace(order.CookieID) == "" {
		return Task{}, ErrReviewGiftNotEligible
	}
	// current、readErr 是最新本地订单，防止详情页旧快照在改挂后向旧账号发送。
	current, readErr := c.store.Orders.Get(ctx, order.OrderID)
	if readErr != nil {
		return Task{}, readErr
	}
	if current.CookieID != order.CookieID || current.ItemID != order.ItemID || current.BuyerID != order.BuyerID || current.ChatID != order.ChatID {
		return Task{}, fmt.Errorf("%w：订单身份已变化，请刷新", ErrReviewGiftNotEligible)
	}
	if db.NormalizeOrderStatus(current.OrderStatus) == "cancelled" {
		return Task{}, fmt.Errorf("%w：订单已取消", ErrReviewGiftNotEligible)
	}
	if db.NormalizeOrderStatus(current.OrderStatus) != "completed" && !current.SystemShipped {
		return Task{}, fmt.Errorf("%w：仅已完成或系统已发货订单可以补发", ErrReviewGiftNotEligible)
	}
	if strings.TrimSpace(current.ItemID) == "" || strings.TrimSpace(current.ChatID) == "" || strings.TrimSpace(current.BuyerID) == "" {
		return Task{}, fmt.Errorf("%w：订单缺少商品、会话或买家身份", ErrReviewGiftNotEligible)
	}
	// stopErr 是整单持久停用门禁，不允许人工补发绕过。
	if stopErr := c.store.Automation.CheckOrderAutomation(ctx, current.CookieID, current.OrderID); stopErr != nil {
		return Task{}, stopErr
	}
	// paused、until、pauseErr 是账号暂停状态、恢复时间与读取错误。
	paused, until, pauseErr := c.store.Cookies.IsPaused(ctx, current.CookieID)
	if pauseErr != nil {
		return Task{}, pauseErr
	}
	if paused {
		return Task{}, fmt.Errorf("%w：账号暂停至 %d", ErrReviewGiftNotEligible, until)
	}
	// enabled、statusErr 是账号启用状态与读取结果，读取失败不开放发送。
	enabled, statusErr := c.store.Cookies.Status(ctx, current.CookieID)
	if statusErr != nil {
		return Task{}, statusErr
	}
	if !enabled {
		return Task{}, fmt.Errorf("%w：账号已停用", ErrReviewGiftNotEligible)
	}
	return Task{Source: "manual", AccountID: current.CookieID, OrderRole: OrderRoleSeller, TriggerType: TriggerBuyerReviewed, OrderID: current.OrderID, ItemID: current.ItemID, ChatID: current.ChatID, BuyerID: current.BuyerID, SpecName: current.SpecName, SpecValue: current.SpecValue, Quantity: current.Quantity, Amount: current.Amount, OrderStatus: current.OrderStatus}, nil
}

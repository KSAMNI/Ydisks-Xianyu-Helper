package automation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"xianyu-go/internal/db"
)

// ErrManualRuleUnsupported 表示该规则类型不允许人工触发，只有付款发货和评价赠品开放人工入口。
var ErrManualRuleUnsupported = errors.New("该规则类型不支持手动触发")

// ErrManualRuleActive 表示同一订单同一规则已有运行，必须先核对结果再重试。
var ErrManualRuleActive = errors.New("该订单已有同一规则的人工运行，请先在自动化异常中核对结果")

// buildManualRuleTriggerKey 生成人工触发规则的幂等键，与自动事件和完整发货的键互不影响。
func buildManualRuleTriggerKey(ruleID int64, orderID string) string {
	return fmt.Sprintf("manual_rule:%d:%s", ruleID, strings.TrimSpace(orderID))
}

// ManualRuleTrigger 对指定订单人工执行一条付款发货或评价赠品规则。
// 人工触发是操作者的明确动作，因此不读取账号自动发货开关、也不校验评价时间窗；
// 但仍校验规则启用状态、规则与订单的账号归属、账号暂停/停用状态以及订单身份字段。
func (c *Center) ManualRuleTrigger(ctx context.Context, order *db.Order, rule db.AutomationRule) (int, error) {
	if c == nil || c.store == nil || c.store.Automation == nil {
		return 0, errors.New("自动化中心未初始化")
	}
	if order == nil {
		return 0, errors.New("订单为空，无法手动触发规则")
	}
	if !rule.Enabled {
		return 0, errors.New("规则已停用，无法手动触发")
	}
	if rule.TriggerType != TriggerOrderPaid && rule.TriggerType != TriggerBuyerReviewed {
		return 0, ErrManualRuleUnsupported
	}
	if strings.TrimSpace(rule.CookieID) != "" && rule.CookieID != order.CookieID {
		return 0, errors.New("规则与订单不属于同一账号")
	}
	if strings.TrimSpace(order.OrderID) == "" {
		return 0, errors.New("订单缺少订单ID")
	}
	if strings.TrimSpace(order.ItemID) == "" {
		return 0, errors.New("订单缺少商品ID，无法匹配自动化规则")
	}
	if strings.TrimSpace(order.ChatID) == "" || strings.TrimSpace(order.BuyerID) == "" {
		return 0, errors.New("订单缺少 chat_id 或 buyer_id，无法发送内容")
	}
	// paused、until、pauseErr 保存账号暂停状态、恢复时间和查询错误；人工触发同样不能在暂停期间消耗卡密。
	paused, until, pauseErr := c.store.Cookies.IsPaused(ctx, order.CookieID)
	if pauseErr != nil {
		return 0, fmt.Errorf("读取账号暂停状态: %w", pauseErr)
	}
	if paused {
		return 0, fmt.Errorf("账号暂停处理中，恢复时间 %d", until)
	}
	// enabled、statusErr 保存账号启用状态和查询错误；停用账号不得消耗卡密。
	enabled, statusErr := c.store.Cookies.Status(ctx, order.CookieID)
	if statusErr != nil {
		return 0, fmt.Errorf("读取账号启用状态: %w", statusErr)
	}
	if !enabled {
		return 0, errors.New("账号已停用，无法手动触发规则")
	}
	// task 保存由订单事实构成的人工规则任务；付款发货强制确认发货，评价赠品不再经过时间窗门禁。
	task := Task{
		Source:               "manual",
		AccountID:            order.CookieID,
		OrderRole:            OrderRoleSeller,
		TriggerType:          rule.TriggerType,
		ChatID:               order.ChatID,
		OrderID:              order.OrderID,
		ItemID:               order.ItemID,
		BuyerID:              order.BuyerID,
		SpecName:             order.SpecName,
		SpecValue:            order.SpecValue,
		Quantity:             order.Quantity,
		Amount:               order.Amount,
		OrderStatus:          order.OrderStatus,
		IsBargain:            order.IsBargain != 0,
		ForceConfirmShipment: rule.TriggerType == TriggerOrderPaid,
		Raw:                  map[string]any{"manual_rule": true},
	}
	// preparedTask、prepareErr 保存订单详情补全后的任务和失败原因。
	preparedTask, prepareErr := c.prepareTask(ctx, task)
	if prepareErr != nil {
		return 0, prepareErr
	}
	// AllowAllItems 固化该规则的全商品授权，避免人工入口绕过规则范围门禁。
	preparedTask.AllowAllItems = ruleAllowsAllItems(rule, preparedTask.TriggerType)
	// preparedTask.ActionPlan 只保留人工即时动作，延迟动作不得进入人工触发流程。
	preparedTask.ActionPlan = c.planner.plan(preparedTask, c.planner.immediateManualActions(rule.Actions))
	if len(preparedTask.ActionPlan) == 0 {
		return 0, errors.New("规则没有可执行的启用动作")
	}
	// rawTask 是去掉明文凭证后的任务快照，供失败重放和人工核对使用。
	rawTask := preparedTask
	rawTask.CookieStr = ""
	// rawJSON、marshalErr 保存脱敏任务快照及其序列化结果。
	rawJSON, marshalErr := json.Marshal(rawTask)
	if marshalErr != nil {
		return 0, fmt.Errorf("保存手动触发运行快照: %w", marshalErr)
	}
	// triggerKey 是本次人工触发的稳定幂等键。
	triggerKey := buildManualRuleTriggerKey(rule.ID, preparedTask.OrderID)
	// runID、started、startErr 保存创建或占用人工运行的结果。
	runID, started, startErr := c.store.Automation.TryStartRun(ctx, db.AutomationRun{
		RuleID: rule.ID, CookieID: preparedTask.AccountID, ItemID: preparedTask.ItemID, OrderID: preparedTask.OrderID,
		BuyerID: preparedTask.BuyerID, ChatID: preparedTask.ChatID, TriggerType: preparedTask.TriggerType, TriggerKey: triggerKey,
		RawEventJSON: string(rawJSON), LeaseExpiresAt: time.Now().UTC().Add(5 * time.Minute).Unix(),
	})
	if startErr != nil {
		return 0, startErr
	}
	if !started {
		return 0, ErrManualRuleActive
	}
	// run、runErr 保存刚创建运行的可比较代次及读取失败原因。
	run, runErr := c.store.Automation.GetRun(ctx, runID)
	if runErr != nil {
		return 0, runErr
	}
	c.audit.record(ctx, preparedTask, auditEvent{eventType: auditEventRunStarted, status: db.AuditStatusRunning,
		ruleID: rule.ID, runID: run.ID, summary: "人工触发规则，共 " + fmt.Sprint(len(preparedTask.ActionPlan)) + " 个动作"})
	// sent、deferred、executeErr 保存实际发送数量、延迟标志和动作失败原因。
	sent, deferred, executeErr := c.executeRunActions(ctx, preparedTask, rule.ID, run, preparedTask.ActionPlan, true)
	if deferred {
		return sent, errors.New("手动触发不应进入延迟队列")
	}
	if errors.Is(executeErr, errAutomationNeedsReview) {
		c.audit.runFinished(ctx, preparedTask, rule.ID, run.ID, db.AuditStatusNeedsReview, sent, executeErr.Error())
		return sent, executeErr
	}
	// finishErr 保存运行收口结果；状态写入失败时由收口函数转为人工核对。
	finishErr := c.finishManualDeliveryRun(runID, run.AttemptCount, sent, executeErr)
	// status、reason 保存审计使用的终态与原因。
	status, reason := db.AuditStatusSuccess, ""
	if executeErr != nil {
		status, reason = db.AuditStatusFailed, executeErr.Error()
	}
	if finishErr != nil {
		status, reason = db.AuditStatusNeedsReview, finishErr.Error()
	}
	c.audit.runFinished(ctx, preparedTask, rule.ID, run.ID, status, sent, reason)
	if c.logger != nil {
		c.logger.Info("手动触发规则完成", "account", preparedTask.AccountID, "order_id", preparedTask.OrderID,
			"rule_id", rule.ID, "trigger", preparedTask.TriggerType, "sent_count", sent)
	}
	return sent, finishErr
}

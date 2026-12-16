package automation

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"xianyu-go/internal/db"
)

// deliveryNotifier 将自动化运行状态转换为可选的多渠道发货结果通知，并通过回调读取构造期固定的通知器。
type deliveryNotifier struct {
	// current 返回构造期固定的通知器实例；为空时不发送外部通知。
	current func() Notifier
	// logger 记录自动化终态通知是否进入统一通知器；不记录通知正文或渠道凭据。
	logger *slog.Logger
	// details 返回补充的通知展示字段（买家昵称、订单号、商品标题、规格、数量、金额和时间）；为空时只发送基础字段。
	details func(ctx context.Context, task Task) map[string]string
}

// triggerAwareNotifier 定义能够按自动化触发类别发送终态通知的可选能力。
type triggerAwareNotifier interface {
	// NotifyAutomationRunForTrigger 按具体自动化触发类别写入终态通知。
	NotifyAutomationRunForTrigger(ctx context.Context, triggerType string, runID int64, accountID, buyerID, itemID, status, message, chatID string)
}

// outboxPreparingNotifier 定义只计算通知 outbox 记录、不执行写入的可选能力，
// 使调用方能把通知与业务状态变更放进同一个数据库事务。
type outboxPreparingNotifier interface {
	// PrepareAutomationRunOutbox 按触发类别计算终态通知应写入的 outbox 记录；渠道查询失败返回错误。
	PrepareAutomationRunOutbox(ctx context.Context, triggerType string, runID int64, accountID, buyerID, itemID, status, message, chatID string) ([]db.NotificationOutboxInput, error)
}

// manualInterventionNotifier 定义没有自动化运行主键的阶段异常通知能力。
type manualInterventionNotifier interface {
	// NotifyManualIntervention 按稳定业务键发送一条必须人工处理的通知。
	NotifyManualIntervention(ctx context.Context, triggerType, accountID, orderID, itemID, buyerID, action, reason, chatID, idempotencyKey string)
}

// autoRateFailureNotifier 定义账号级自动评价终态通知能力；统一通知器实现该能力。
// 不具备该能力的旧通知器保持静默，不得影响评价动作结果。
type autoRateFailureNotifier interface {
	// NotifyAutoRateFailure 发送一次自动评价终态失败或人工核对通知。
	// status 取 failed（重试耗尽或永久失败）或 needs_review（运行被隔离为人工核对）；
	// reason 只能是失败原因摘要，idempotencyKey 必须由运行键与终态构成以保证同一终态只通知一次。
	NotifyAutoRateFailure(ctx context.Context, accountID, orderID, status, reason, idempotencyKey string)
}

// detailedTriggerNotifier 定义带补充展示字段的自动化触发类别终态通知能力；统一通知器实现该能力。
type detailedTriggerNotifier interface {
	// NotifyAutomationRunForTriggerDetail 按触发类别写入终态通知，fields 是补充的中文标签展示字段。
	NotifyAutomationRunForTriggerDetail(ctx context.Context, triggerType string, runID int64, accountID, buyerID, itemID, status, message, chatID string, fields map[string]string)
}

// detailedRunNotifier 定义带补充展示字段的旧统一自动化终态通知能力。
type detailedRunNotifier interface {
	// NotifyAutomationRunDetail 写入统一自动化终态通知，fields 是补充的中文标签展示字段。
	NotifyAutomationRunDetail(ctx context.Context, runID int64, accountID, buyerID, itemID, status, message, chatID string, fields map[string]string)
}

// detailedOutboxPreparer 定义带补充展示字段的事务内 outbox 计算能力。
type detailedOutboxPreparer interface {
	// PrepareAutomationRunOutboxDetail 按触发类别计算 outbox 记录，fields 是补充的中文标签展示字段。
	PrepareAutomationRunOutboxDetail(ctx context.Context, triggerType string, runID int64, accountID, buyerID, itemID, status, message, chatID string, fields map[string]string) ([]db.NotificationOutboxInput, error)
}

// stockAlertNotifier 定义卡密组库存告急通知能力；旧通知器不具备该能力时保持静默，不影响发货结果。
type stockAlertNotifier interface {
	// NotifyStockLow 向触发发货的账号写入一条库存告急通知，idempotencyKey 由卡密组和告警序号构成。
	NotifyStockLow(ctx context.Context, accountID string, cardID int64, cardName string, remaining, threshold int64, idempotencyKey string)
}

// notifyResult 根据规则执行结果发送通知；成功且实际发出了内容才通知，避免无匹配动作的空跑刷屏。
// runID 与 status 会传给持久化 outbox，防止恢复扫描对同一运行重复排队；通知附带任务上下文中的买家、订单、规格、数量、金额与时间字段。
func (n deliveryNotifier) notifyResult(ctx context.Context, task Task, runID int64, status string, sent int, errMsg string) {
	if status == "canceled" {
		return
	}
	// notifier 是当前可选的外部通知器。
	notifier := n.current()
	if notifier == nil {
		if n.logger != nil {
			n.logger.Warn("自动化终态通知未触发：通知器未注入", "run_id", runID, "account_id", task.AccountID, "status", status)
		}
		return
	}
	if n.logger != nil {
		n.logger.Info("自动化终态通知已触发", "run_id", runID, "account_id", task.AccountID, "status", status, "sent_count", sent)
	}
	// triggerName 是面向用户展示的自动化触发类型名称。
	triggerName := map[string]string{
		TriggerOrderCreated:         "拍下改价",
		TriggerOrderPaid:            "付款发货",
		TriggerBuyerReviewed:        "评价赠品",
		TriggerReviewMissingTimeout: "求评价",
	}[task.TriggerType]
	if triggerName == "" {
		triggerName = task.TriggerType
	}
	// fields 是补充的业务展示字段；没有注入补充函数时为空，通知保持旧的基础字段。
	fields := n.detailFields(ctx, task)
	// notifyForTrigger 优先使用带补充字段的通知能力，旧替身或兼容实现回退到既有入口。
	notifyForTrigger := func(notificationMessage string) {
		// detailed、ok 表示通知器是否实现了带补充字段的触发类型通知能力，支持时优先走该入口。
		if detailed, ok := notifier.(detailedTriggerNotifier); ok {
			detailed.NotifyAutomationRunForTriggerDetail(ctx, task.TriggerType, runID, task.AccountID, task.BuyerID, task.ItemID, status, notificationMessage, task.ChatID, fields)
			return
		}
		// triggerAware、ok 表示通知器是否只支持按触发类型区分通知；旧兼容实现走该入口。
		if triggerAware, ok := notifier.(triggerAwareNotifier); ok {
			triggerAware.NotifyAutomationRunForTrigger(ctx, task.TriggerType, runID, task.AccountID, task.BuyerID, task.ItemID, status, notificationMessage, task.ChatID)
			return
		}
		// detailed、ok 表示通知器是否支持带补充字段的运行通知；不支持时回退到最基础入口。
		if detailed, ok := notifier.(detailedRunNotifier); ok {
			detailed.NotifyAutomationRunDetail(ctx, runID, task.AccountID, task.BuyerID, task.ItemID, status, notificationMessage, task.ChatID, fields)
			return
		}
		notifier.NotifyAutomationRun(ctx, runID, task.AccountID, task.BuyerID, task.ItemID, status, notificationMessage, task.ChatID)
	}
	if status == "success" {
		// message 是成功通知正文。
		message := fmt.Sprintf("✅ %s成功（订单 %s，已发送 %d 条）", triggerName, task.OrderID, sent)
		notifyForTrigger(message)
		return
	}
	// message 明确区分人工核对与可重试失败，运行编号和已确认动作数用于定位，不把动作数解释成卡密张数。
	message := fmt.Sprintf("🚨 %s失败（订单 %s）：%s", triggerName, task.OrderID, errMsg)
	if status == "needs_review" {
		// orderLabel 在无可信订单身份时明确提示缺失，不按聊天或时间猜单。
		orderLabel := task.OrderID
		if orderLabel == "" {
			orderLabel = "尚未关联订单"
		}
		message = fmt.Sprintf("⚠️ 需要人工处理\n任务：%s\n账号：%s\n订单：%s\n运行编号：%d\n已确认完成动作：%d\n原因：%s\n请到自动化规则页核对订单，选择安全继续、终止本次任务或停止此订单全部自动化。已发送或正在执行的请求不能撤回。", triggerName, task.AccountID, orderLabel, runID, sent, errMsg)
	}
	notifyForTrigger(message)
}

// notifyRunNeedsReview 通知运行需要人工核对，并复用统一结果通知格式。
func (n deliveryNotifier) notifyRunNeedsReview(ctx context.Context, run db.AutomationRun, reason string) {
	if n.current() == nil {
		return
	}
	n.notifyResult(ctx, taskFromRunSnapshot(run), run.ID, "needs_review", run.SentCount, "需要人工核对："+reason)
}

// notifyManualIntervention 通知没有运行主键的自动化阶段已经停止，需要用户人工处理。
func (n deliveryNotifier) notifyManualIntervention(ctx context.Context, task Task, action, reason, idempotencyKey string) {
	// notifier 是当前可选通知器；旧兼容实现不具备独立人工处理入口时只记录中文告警。
	notifier := n.current()
	if notifier == nil {
		if n.logger != nil {
			n.logger.Warn("人工处理通知未触发：通知器未注入", "account", task.AccountID, "order_id", task.OrderID, "action", action)
		}
		return
	}
	// capable 表示通知器是否支持不依赖自动化运行主键的人工处理事件。
	capable, ok := notifier.(manualInterventionNotifier)
	if !ok {
		if n.logger != nil {
			n.logger.Warn("人工处理通知未触发：通知器不支持阶段告警", "account", task.AccountID, "order_id", task.OrderID, "action", action)
		}
		return
	}
	capable.NotifyManualIntervention(ctx, task.TriggerType, task.AccountID, task.OrderID, task.ItemID, task.BuyerID, action, reason, task.ChatID, idempotencyKey)
}

// prepareRunNeedsReviewOutbox 计算「运行需要人工核对」通知应写入的 outbox 记录，正文与 notifyRunNeedsReview 一致。
// supported 为 false 表示没有通知器或通知器不支持事务内入队，调用方应改用 notifyRunNeedsReview 的尽力通知路径。
func (n deliveryNotifier) prepareRunNeedsReviewOutbox(ctx context.Context, run db.AutomationRun, reason string) (messages []db.NotificationOutboxInput, supported bool, err error) {
	// notifier 是当前通知器；为空时不支持事务内入队。
	notifier := n.current()
	if notifier == nil {
		return nil, false, nil
	}
	// fields 保存从运行快照恢复的业务展示字段，与 notifyRunNeedsReview 保持一致。
	fields := n.detailFields(ctx, taskFromRunSnapshot(run))
	// body 的正文复用统一的失败通知格式。
	body := fmt.Sprintf("🚨 %s失败（订单 %s）：%s", "付款发货", run.OrderID, "需要人工核对："+reason)
	// detailed、ok 表示通知器是否支持在事务内计算带补充字段的 outbox 记录，支持时优先使用。
	if detailed, ok := notifier.(detailedOutboxPreparer); ok {
		messages, err = detailed.PrepareAutomationRunOutboxDetail(ctx, run.TriggerType, run.ID, run.CookieID, run.BuyerID, run.ItemID, "needs_review", body, run.ChatID, fields)
		return messages, true, err
	}
	// preparer、ok 保存通知器是否支持只计算 outbox 记录。
	preparer, ok := notifier.(outboxPreparingNotifier)
	if !ok {
		return nil, false, nil
	}
	messages, err = preparer.PrepareAutomationRunOutbox(ctx, run.TriggerType, run.ID, run.CookieID, run.BuyerID, run.ItemID, "needs_review", body, run.ChatID)
	return messages, true, err
}

// detailFields 返回当前任务补充的通知展示字段；未注入补充函数时返回空映射。
func (n deliveryNotifier) detailFields(ctx context.Context, task Task) map[string]string {
	if n.details == nil {
		return nil
	}
	return n.details(ctx, task)
}

// taskFromRunSnapshot 从自动化运行记录恢复通知所需的非敏感任务上下文。
// run 提供账号、订单、买家、聊天和触发类型等稳定标识；RawEventJSON 是创建运行时的任务快照（CookieStr 已清空），
// 用于补全买家昵称、规格、数量与金额；解析失败时只使用运行记录中的最小上下文。
func taskFromRunSnapshot(run db.AutomationRun) Task {
	// task 保存从运行记录恢复出的最小任务上下文，后续只用快照补全展示字段，不覆盖归属标识。
	task := Task{
		AccountID: run.CookieID, BuyerID: run.BuyerID, ItemID: run.ItemID,
		ChatID: run.ChatID, OrderID: run.OrderID, TriggerType: run.TriggerType,
	}
	// snapshot 保存解析出的运行任务快照；只用于补全展示字段，不覆盖运行记录中已经确认的归属标识。
	var snapshot Task
	if strings.TrimSpace(run.RawEventJSON) == "" || json.Unmarshal([]byte(run.RawEventJSON), &snapshot) != nil {
		return task
	}
	if snapshot.BuyerNickname != "" {
		task.BuyerNickname = snapshot.BuyerNickname
	}
	if snapshot.SpecName != "" {
		task.SpecName = snapshot.SpecName
	}
	if snapshot.SpecValue != "" {
		task.SpecValue = snapshot.SpecValue
	}
	if snapshot.Quantity != "" {
		task.Quantity = snapshot.Quantity
	}
	if snapshot.Amount != "" {
		task.Amount = snapshot.Amount
	}
	return task
}

package adapter

import (
	"context"
	"errors"
	"fmt"
	"strings"

	automationapp "xianyu-go/internal/application/automation"
	"xianyu-go/internal/automation"
	"xianyu-go/internal/db"
)

// AutomationManualRunRepository 把“聊天内人工触发自动化规则”用例适配到数据库读取与自动化中心执行。
// 它只承担归属校验与错误语义转换，不复制自动化中心的人工触发业务规则。
type AutomationManualRunRepository struct {
	// store 保存规则与订单读取入口；Store 不向应用层暴露。
	store *db.Store
	// center 是执行人工规则动作的自动化中心；nil 表示当前装配未注入执行能力，调用时返回未初始化错误。
	center *automation.Center
}

// NewAutomationManualRunRepository 构造人工触发规则的适配器；Store 与自动化中心均由组合根一次性注入。
func NewAutomationManualRunRepository(store *db.Store, center *automation.Center) *AutomationManualRunRepository {
	return &AutomationManualRunRepository{store: store, center: center}
}

// RunManualRule 在完成规则归属、订单归属与账号一致性校验后执行人工触发。
// 所有归属失败统一返回 automationapp.ErrRuleNotFound，避免向调用方泄露其他用户的规则或订单是否存在。
func (r *AutomationManualRunRepository) RunManualRule(ctx context.Context, userID, ruleID int64, orderID string) (int, error) {
	// validateErr 表示适配器缺少数据库或自动化中心依赖时的装配错误。
	if validateErr := r.validate(); validateErr != nil {
		return 0, validateErr
	}
	// rule、ruleErr 保存规则读取结果及失败原因；规则不存在与其他数据库错误必须区分处理。
	rule, ruleErr := r.store.Automation.Get(ctx, ruleID)
	if ruleErr != nil {
		if errors.Is(ruleErr, db.ErrNotFound) {
			return 0, automationapp.ErrRuleNotFound
		}
		return 0, ruleErr
	}
	if rule == nil || rule.UserID != userID {
		return 0, automationapp.ErrRuleNotFound
	}
	// order、orderErr 保存订单读取结果及失败原因；订单不存在同样按规则不可见处理。
	order, orderErr := r.store.Orders.Get(ctx, strings.TrimSpace(orderID))
	if orderErr != nil {
		if errors.Is(orderErr, db.ErrNotFound) {
			return 0, automationapp.ErrRuleNotFound
		}
		return 0, orderErr
	}
	if order == nil || order.CookieID != rule.CookieID {
		return 0, automationapp.ErrRuleNotFound
	}
	// 缺少自动化中心时无法执行动作；归属校验先于该依赖校验，避免改变归属错误的可见性。
	if r.center == nil {
		return 0, errors.New("人工触发规则缺少自动化中心")
	}
	// sent、triggerErr 保存人工触发实际发送数量及失败原因。
	sent, triggerErr := r.center.ManualRuleTrigger(ctx, order, *rule)
	return sent, translateManualRuleError(triggerErr)
}

// validate 检查适配器是否具备执行人工触发所需的 Store 子仓储；自动化中心在执行前单独校验。
func (r *AutomationManualRunRepository) validate() error {
	if r == nil || r.store == nil || r.store.Automation == nil || r.store.Orders == nil {
		return errors.New("人工触发规则适配器未初始化")
	}
	return nil
}

// translateManualRuleError 把自动化中心的人工触发错误转换为应用层可判定错误。
// 返回值同时包裹应用层语义错误和原始错误，使上层既可用应用包判断类型，也能用 errors.Is 匹配自动化中心错误。
func translateManualRuleError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, automation.ErrManualRuleUnsupported) {
		return fmt.Errorf("%w: %w", automationapp.ErrManualRuleUnsupported, err)
	}
	if errors.Is(err, automation.ErrManualRuleActive) {
		return fmt.Errorf("%w: %w", automationapp.ErrManualRuleActive, err)
	}
	return err
}

var _ automationapp.ManualRunRepository = (*AutomationManualRunRepository)(nil)

package automation

import (
	"context"
	"errors"
	"strings"
	"xianyu-go/internal/db"
)

// reviewReplayReason 在 ctx 预算内重读 task 的当前身份与账号开关；返回隔离原因或存储错误，不调用平台。
func (r automationRunCoordinator) reviewReplayReason(ctx context.Context, task Task) (string, error) {
	// order、err 是最新订单与读取失败，未知事实不能继续发送。
	order, err := r.store.Orders.Get(ctx, task.OrderID)
	if errors.Is(err, db.ErrNotFound) || (err == nil && order == nil) {
		return "评价赠品订单事实缺失，需要人工处理", nil
	}
	if err != nil {
		return "", err
	}
	if order.CookieID != task.AccountID || order.ItemID != task.ItemID || order.BuyerID != task.BuyerID || order.ChatID != task.ChatID {
		return "评价赠品订单归属或商品、买家、会话身份已变化，需要人工处理", nil
	}
	// status 是规范化订单状态，取消不能被历史系统发货标记放行。
	status := db.NormalizeOrderStatus(order.OrderStatus)
	// 自动评价沿用已收到评价事实的准入；只有明确人工补发额外要求完成或系统已发货。
	if status == "cancelled" || status == "canceled" || (task.Source == "manual" && status != "completed" && !order.SystemShipped) {
		return "订单当前不满足评价赠品发送条件，需要人工处理", nil
	}
	// 自动消息允许平台未提供商品身份；人工补发必须具备完整身份，已有身份变化仍由上方比较拒绝。
	if task.Source == "manual" && (strings.TrimSpace(order.BuyerID) == "" || strings.TrimSpace(order.ItemID) == "" || strings.TrimSpace(order.ChatID) == "") {
		return "评价赠品订单身份不完整，需要人工处理", nil
	}
	// stopErr 是整单持久停用事实，每个外部动作前都必须检查。
	if stopErr := r.store.Automation.CheckOrderAutomation(ctx, task.AccountID, task.OrderID); stopErr != nil {
		return "", stopErr
	}
	// enabled、statusErr 检查账号仍启用，失败关闭。
	enabled, statusErr := r.store.Cookies.Status(ctx, task.AccountID)
	if statusErr != nil {
		return "", statusErr
	}
	if !enabled {
		return "评价赠品账号已停用，需要人工处理", nil
	}
	// paused、pauseErr 检查账号临时暂停，不能恢复时绕过。
	paused, _, pauseErr := r.store.Cookies.IsPaused(ctx, task.AccountID)
	if pauseErr != nil {
		return "", pauseErr
	}
	if paused {
		return "评价赠品账号已暂停，需要人工处理", nil
	}
	return "", nil
}

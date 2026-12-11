package automation

import (
	"context"
	"errors"
	"strings"
	"testing"

	"xianyu-go/internal/db"
)

// TestReviewReplayAdmission 使用 t 验证人工与自动来源准入区别，全部行为仅访问临时 SQLite。
func TestReviewReplayAdmission(t *testing.T) {
	// cases 列出当前状态、消息身份和账号授权组合，不以历史消息覆盖当前订单事实。
	cases := []struct {
		// name 标识业务分支，source 区分人工授权与自动消息。
		name, source string
		// status 是当前订单状态；item 是当前与消息共有的商品身份。
		status, item string
		// changed 表示快照买家与当前订单不一致，missing 表示订单事实不存在。
		changed, missing bool
		// disabled、paused 表示账号当前不再允许执行。
		disabled, paused bool
		// shipped 表示已持久化的系统发货事实。
		shipped bool
		// want 是必须拒绝的原因片段，空值表示允许继续。
		want string
	}{
		{name: "自动兼容缺失商品", source: "ws", status: "pending_ship"},
		{name: "人工完成", source: "manual", status: "completed", item: "item"},
		{name: "人工系统发货", source: "manual", status: "pending_ship", item: "item", shipped: true},
		{name: "人工缺商品", source: "manual", status: "completed", want: "身份不完整"},
		{name: "人工未发货", source: "manual", status: "pending_ship", item: "item", want: "不满足"},
		{name: "取消拒绝自动", source: "ws", status: "cancelled", item: "item", shipped: true, want: "不满足"},
		{name: "身份变化", source: "ws", status: "completed", item: "item", changed: true, want: "身份已变化"},
		{name: "订单缺失", source: "manual", missing: true, want: "事实缺失"},
		{name: "账号停用", source: "ws", status: "completed", item: "item", disabled: true, want: "已停用"},
		{name: "账号暂停", source: "manual", status: "completed", item: "item", paused: true, want: "已暂停"},
	}
	// scenario 是单个隔离场景，子测试不并发共享环境变量。
	for _, scenario := range cases {
		// t 拥有本场景临时连接与断言生命周期。
		t.Run(scenario.name, func(t *testing.T) {
			// store、cleanup 拥有仅本场景可见的数据库。
			store, cleanup := newAutomationTestStore(t)
			defer cleanup()
			// ctx 控制本地查询预算，不发起外部请求。
			ctx := context.Background()
			if !scenario.missing {
				// err 表示当前订单事实写入失败。
				if err := store.Orders.Upsert(ctx, "review-order", db.OrderUpsertOpts{CookieID: "cid", ItemID: scenario.item, BuyerID: "buyer", ChatID: "chat", OrderStatus: scenario.status, SystemShipped: &scenario.shipped}); err != nil {
					t.Fatal(err)
				}
			}
			if scenario.disabled {
				// err 表示关闭账号失败，不能继续使用未生效的夹具。
				if err := store.Cookies.SetStatus(ctx, "cid", false); err != nil {
					t.Fatal(err)
				}
			}
			if scenario.paused {
				// err 表示设置账号暂停一分钟失败，当前动作必须尊重该暂停。
				if _, err := store.Cookies.SetPause(ctx, "cid", 1); err != nil {
					t.Fatal(err)
				}
			}
			// task 是原始动作身份快照，不能借当前订单更换接收者。
			task := Task{AccountID: "cid", OrderID: "review-order", ItemID: scenario.item, BuyerID: "buyer", ChatID: "chat", Source: scenario.source, TriggerType: TriggerBuyerReviewed}
			if scenario.changed {
				task.BuyerID = "another-buyer"
			}
			// coordinator 只注入仓储，确保准入阶段不依赖平台能力。
			coordinator := automationRunCoordinator{store: store}
			// reason、err 是稳定业务拒绝与存储失败，二者不能混淆。
			reason, err := coordinator.reviewReplayReason(ctx, task)
			if err != nil || (scenario.want == "" && reason != "") || (scenario.want != "" && !strings.Contains(reason, scenario.want)) {
				t.Fatalf("准入结果 reason=%q err=%v，期望原因=%q", reason, err, scenario.want)
			}
			// canceled、cancel 验证取消传播，不允许错误地按空记录放行。
			canceled, cancel := context.WithCancel(ctx)
			cancel()
			// cancelErr 是已取消数据库查询的结果。
			_, cancelErr := coordinator.reviewReplayReason(canceled, task)
			if !errors.Is(cancelErr, context.Canceled) {
				t.Fatalf("取消未传播: %v", cancelErr)
			}
		})
	}
}

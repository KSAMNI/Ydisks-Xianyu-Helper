package automation

import (
	"context"
	"errors"
	"testing"

	"xianyu-go/internal/db"
	"xianyu-go/internal/xianyu/mtop"
)

// flowerTestClient 提供本地求花结果，无真实账号或网络；继承旧评价能力以验证窄接口兼容。
type flowerTestClient struct {
	*fakeAccountTaskClient                    // 旧任务替身保留评价及擦亮行为。
	calls                  int                // 当前求花逻辑调用次数。
	failure                error              // 预置平台失败类别。
	cancel                 context.CancelFunc // 模拟外部结果返回前取消扫描。
}

// RequireFlower 记录一次调用；ctx、cookie 和 order 仅用于满足端口，不输出凭证。
func (f *flowerTestClient) RequireFlower(ctx context.Context, cookie, order string) (*mtop.AccountTaskResult, error) {
	f.calls++
	if f.cancel != nil {
		f.cancel()
	}
	if f.failure != nil {
		return nil, f.failure
	}
	return &mtop.AccountTaskResult{Success: true}, nil
}

// TestAutoFlowerBoundedAndIdempotent 验证默认关闭、最多五单、成功事实及次轮不重复发送。
func TestAutoFlowerBoundedAndIdempotent(t *testing.T) {
	// store 和 cleanup 是迁移后的本地数据库及释放责任。
	store, cleanup := newAutomationTestStore(t)
	defer cleanup()
	// ctx 是无外部平台的任务上下文。
	ctx := context.Background()
	seedLocalCompletedOrders(t, store, ctx, "f1", "f2", "f3", "f4", "f5", "f6")
	// client 是唯一求花替身，center 使用旧窄 AccountTaskClient 装配。
	client := &flowerTestClient{fakeAccountTaskClient: &fakeAccountTaskClient{}}
	// center 提供完整生产状态及 Cookie 持久化链路。
	center := NewWithDependencies(store, testSenderProvider{sender: &testSender{}}, nil, CenterDependencies{AccountTaskClient: client})
	// setting 初始关闭求花，不触发任何平台请求。
	setting := db.AccountTaskSettings{CookieID: "cid"}
	// err 是关闭状态运行的错误，关闭开关不应产生外部副作用。
	if _, err := center.taskRunner.runAutoFlower(ctx, setting); err != nil {
		t.Fatal(err)
	} // err 是关闭状态任务错误。
	if client.calls != 0 {
		t.Fatal("默认关闭仍调用平台")
	}
	setting.AutoFlowerEnabled = true
	// first 和 firstErr 是首次有界执行结果。
	first, firstErr := center.taskRunner.runAutoFlower(ctx, setting)
	if firstErr != nil || first.Success != 5 || client.calls != 5 {
		t.Fatalf("first=%+v calls=%d err=%v", first, client.calls, firstErr)
	}
	// second 和 secondErr 是剩余候选执行结果。
	second, secondErr := center.taskRunner.runAutoFlower(ctx, setting)
	if secondErr != nil || second.Success != 1 || client.calls != 6 {
		t.Fatalf("second=%+v calls=%d err=%v", second, client.calls, secondErr)
	}
	// third 和 thirdErr 验证六单均成功后再无候选。
	third, thirdErr := center.taskRunner.runAutoFlower(ctx, setting)
	if thirdErr != nil || third.Found != 0 || client.calls != 6 {
		t.Fatalf("third=%+v err=%v", third, thirdErr)
	}
}

// TestAutoFlowerUnknownAndRiskNeverReplay 验证未知结果隔离、人工通知、风险同账号立即终止且不冷却重放。
func TestAutoFlowerUnknownAndRiskNeverReplay(t *testing.T) {
	// failure 是覆盖未知网络、风控、会话和 Token 阻断的本地错误。
	for _, failure := range []error{errors.New("local network failure"), &mtop.MTopResponseError{Kind: mtop.MTopErrorRiskVerification}, &mtop.MTopResponseError{Kind: mtop.MTopErrorSessionExpired}, &mtop.MTopResponseError{Kind: mtop.MTopErrorTokenExpired}} {
		// 子测试只使用预置错误，不触发真实请求。
		t.Run(failure.Error(), func(t *testing.T) {
			// store 和 cleanup 为每个错误分支建立独立数据库。
			store, cleanup := newAutomationTestStore(t)
			defer cleanup()
			// ctx 是求花本地执行生命周期。
			ctx := context.Background()
			seedLocalCompletedOrders(t, store, ctx, "f1", "f2")
			// client 是注入失败的本地平台替身。
			client := &flowerTestClient{fakeAccountTaskClient: &fakeAccountTaskClient{}, failure: failure}
			// notifier 记录独立人工处理通知。
			notifier := &triggerAwareNotificationProbe{}
			// center 组装真实事实仓储与本地平台替身。
			center := NewWithDependencies(store, testSenderProvider{sender: &testSender{}}, nil, CenterDependencies{AccountTaskClient: client, Notifier: notifier})
			// setting 只启用求花，其他任务不参与。
			setting := db.AccountTaskSettings{CookieID: "cid", AutoFlowerEnabled: true}
			// runErr 保留结果未知分类，不可当作可重试普通失败。
			_, runErr := center.taskRunner.runAutoFlower(ctx, setting)
			if !errors.Is(runErr, errAutomationNeedsReview) || client.calls != 1 {
				t.Fatalf("calls=%d err=%v", client.calls, runErr)
			}
			// status 是单次发送运行的本地隔离状态。
			var status string
			// err 是唯一求花运行隔离状态的本地查询错误。
			if err := store.DB.QueryRowContext(ctx, `SELECT status FROM account_task_runs WHERE task_type='auto_flower'`).Scan(&status); err != nil {
				t.Fatal(err)
			} // err 是隔离事实查询失败。
			if status != "needs_review" {
				t.Fatalf("status=%s", status)
			}
			if notifier.manualCalls != 1 || notifier.manualKey == "" {
				t.Fatalf("人工通知 calls=%d key缺失=%v", notifier.manualCalls, notifier.manualKey == "")
			}
			if isPlatformBlockErr(failure) {
				_, _ = center.taskRunner.runAutoFlower(ctx, setting)
				if client.calls != 1 {
					t.Fatal("风险批次被下一轮自动重放")
				}
			}
		})
	}
}

// TestAutoFlowerCanceledSuccessPreservesFact 验证外部明确成功后取消扫描仍可使用补偿上下文保存事实。
func TestAutoFlowerCanceledSuccessPreservesFact(t *testing.T) {
	// store 和 cleanup 是独立本地数据库。
	store, cleanup := newAutomationTestStore(t)
	defer cleanup()
	// ctx 和 cancel 模拟扫描生命周期在远端成功后结束。
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	seedLocalCompletedOrders(t, store, ctx, "f1")
	// client 取消扫描但明确返回成功。
	client := &flowerTestClient{fakeAccountTaskClient: &fakeAccountTaskClient{}, cancel: cancel}
	// center 仍须保留结果已知与本地落库的区别。
	center := NewWithDependencies(store, testSenderProvider{sender: &testSender{}}, nil, CenterDependencies{AccountTaskClient: client})
	// summary 和 runErr 是补偿收口后的执行结果。
	summary, runErr := center.taskRunner.runAutoFlower(ctx, db.AccountTaskSettings{CookieID: "cid", AutoFlowerEnabled: true})
	if runErr != nil || summary.Success != 1 {
		t.Fatalf("summary=%+v err=%v", summary, runErr)
	}
}

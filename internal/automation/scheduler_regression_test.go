package automation

import (
	"context"
	"testing"
	"time"
	"xianyu-go/internal/db"
	"xianyu-go/internal/xianyu/mtop"
)

// blockingSchedulerClient 阻塞账号评价，直到 owner Context 取消；继承其他平台替身，无真实网络。
type blockingSchedulerClient struct {
	*fakeAccountTaskClient               // 其他账号任务仍使用本地替身。
	started                chan struct{} // 评价开始时由唯一调用方关闭，测试据此确认慢任务已在运行。
}

// RateBuyer 阻塞 ctx 生命周期以模拟慢 MTOP，cookie、order、feedback 不记录或输出。
func (f *blockingSchedulerClient) RateBuyer(ctx context.Context, cookie, order, feedback string) (*mtop.AccountTaskResult, error) {
	close(f.started)
	<-ctx.Done()
	return nil, ctx.Err()
}

// TestSchedulerIsolationAndJoin 验证慢账号任务不会阻塞秒级延期，取消时 WaitContext 等待全部三个循环。
func TestSchedulerIsolationAndJoin(t *testing.T) {
	// store 和 cleanup 是迁移后的本地数据库。
	store, cleanup := newAutomationTestStore(t)
	defer cleanup()
	// ctx 是配置和候选写入的本地上下文。
	ctx := context.Background()
	seedLocalCompletedOrders(t, store, ctx, "blocked-rate")
	// saveErr 是自动评价开关写入失败。
	if saveErr := store.AccountTasks.Upsert(ctx, db.AccountTaskSettings{CookieID: "cid", AutoRateEnabled: true}); saveErr != nil {
		t.Fatal(saveErr)
	}
	// client 的 started 信号只关闭一次，长扫描周期保证同类任务不重叠。
	client := &blockingSchedulerClient{fakeAccountTaskClient: &fakeAccountTaskClient{}, started: make(chan struct{})}
	// center 使用注入的本地慢客户端，不会真实平台出站。
	center := NewWithDependencies(store, testSenderProvider{sender: &testSender{}}, nil, CenterDependencies{AccountTaskClient: client})
	// scheduler 通过生产 Run 启动三个独立循环。
	scheduler := NewScheduler(center)
	scheduler.interval = time.Hour
	scheduler.deferredInterval = 10 * time.Millisecond
	// runCtx 和 cancel 由测试拥有，结束时回收全部循环后才能关闭数据库。
	runCtx, cancel := context.WithCancel(ctx)
	defer func() { cancel(); scheduler.Wait() }()
	go scheduler.Run(runCtx)
	select {
	case <-client.started:
	case <-time.After(time.Second):
		t.Fatal("账号慢任务未启动")
	}
	// insertErr 在慢任务期间加入已达最后一次尝试的非法延期任务，独立循环应完成终态收口。
	if _, insertErr := store.DB.ExecContext(ctx, `INSERT INTO automation_pending_tasks(task_key,cookie_id,trigger_type,task_json,due_at,status,attempt_count,lease_expires_at,error_message) VALUES('isolation','cid',?,'broken',0,'pending',4,0,'')`, TriggerBuyerReviewed); insertErr != nil {
		t.Fatal(insertErr)
	}
	// deadline 是本地延期处理的有限验证预算。
	deadline := time.Now().Add(time.Second)
	for {
		// status 是延期记录终态，解析失败应转 dead_letter 而不是等账号任务完成。
		var status string
		// queryErr 是本地状态查询失败，不能作为任务尚未完成而忽略。
		if queryErr := store.DB.QueryRowContext(ctx, `SELECT status FROM automation_pending_tasks WHERE task_key='isolation'`).Scan(&status); queryErr != nil {
			t.Fatal(queryErr)
		}
		if status == "dead_letter" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("慢账号任务阻塞延期 status=%s", status)
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	// waitCtx 和 waitCancel 给三个循环 join 提供明确退出预算。
	waitCtx, waitCancel := context.WithTimeout(ctx, 2*time.Second)
	defer waitCancel()
	// waitErr 是三个调度循环未能按 owner 取消完成回收的错误。
	if waitErr := scheduler.WaitContext(waitCtx); waitErr != nil {
		t.Fatal(waitErr)
	} // waitErr 是未按取消回收全部循环的错误。
}

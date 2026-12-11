package db

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// TestAccountTaskFlowerFacts 验证求花关闭默认值、持久化配置、72 小时窗口和成功事实幂等；t 拥有本地数据库清理。
func TestAccountTaskFlowerFacts(t *testing.T) {
	// store 和 cleanup 是迁移后的 SQLite 数据库及释放责任，不访问生产服务。
	store, cleanup := newTestDB(t)
	defer cleanup()
	// ctx 是本地事实仓储生命周期。
	ctx := context.Background()
	// created 和 createErr 是测试用户创建结果。
	if created, createErr := store.Users.Create(ctx, "flower-user", "flower@example.com", "pw"); createErr != nil || !created {
		t.Fatal(createErr)
	}
	// user 和 userErr 是测试账号所属的非敏感身份。
	user, userErr := store.Users.GetByUsername(ctx, "flower-user")
	if userErr != nil {
		t.Fatal(userErr)
	}
	// saveErr 是非生产账号写入错误。
	if saveErr := store.Cookies.Save(ctx, "flower", "local", user.ID); saveErr != nil {
		t.Fatal(saveErr)
	}
	// defaults 和 defaultErr 是旧账号缺省求花状态。
	defaults, defaultErr := store.AccountTasks.Get(ctx, "flower")
	if defaultErr != nil || defaults.AutoFlowerEnabled {
		t.Fatalf("defaults=%+v err=%v", defaults, defaultErr)
	}
	// saveErr 是求花设置持久化错误。
	if saveErr := store.AccountTasks.Upsert(ctx, AccountTaskSettings{CookieID: "flower", AutoFlowerEnabled: true}); saveErr != nil {
		t.Fatal(saveErr)
	}
	// enabled 和 enabledErr 是只有求花开启的账号扫描结果。
	enabled, enabledErr := store.AccountTasks.Enabled(ctx)
	if enabledErr != nil || len(enabled) != 1 || !enabled[0].AutoFlowerEnabled {
		t.Fatalf("enabled=%+v err=%v", enabled, enabledErr)
	}
	// index 为订单标识下标，age 为距当前时钟的小时数（负数代表未来时间）。
	for index, age := range []int{1, 71, 73, -1} {
		// orderID 和 completed 是当前订单及跨方言 UTC 文本完成事实。
		orderID, completed := fmt.Sprintf("f%d", index), time.Now().UTC().Add(-time.Duration(age)*time.Hour).Format(time.RFC3339Nano)
		// writeErr 是本地候选夹具写入错误。
		if _, writeErr := store.DB.ExecContext(ctx, `INSERT INTO orders(order_id,cookie_id,order_status,completed_at) VALUES(?,?,'completed',?)`, orderID, "flower", completed); writeErr != nil {
			t.Fatal(writeErr)
		}
	}
	// candidates 和 candidateErr 只应返回两个窗口内非未来订单。
	candidates, candidateErr := store.AccountTasks.DueAutoFlowerOrderIDs(ctx, "flower", 100)
	if candidateErr != nil || len(candidates) != 2 {
		t.Fatalf("candidates=%v err=%v", candidates, candidateErr)
	}
	// markErr 是平台成功后的本地事实写入错误。
	if markErr := store.AccountTasks.MarkOrderFlowerRequested(ctx, "flower", "f0"); markErr != nil {
		t.Fatal(markErr)
	}
	// firstFact 是首次求花成功时间，重复写入不得覆盖。
	var firstFact string
	// queryErr 是读取首次求花成功时间的本地查询错误。
	if queryErr := store.DB.QueryRowContext(ctx, `SELECT flower_requested_at FROM orders WHERE order_id='f0'`).Scan(&firstFact); queryErr != nil {
		t.Fatal(queryErr)
	}
	// markErr 是再次写入相同订单成功事实的错误。
	if markErr := store.AccountTasks.MarkOrderFlowerRequested(ctx, "flower", "f0"); markErr != nil {
		t.Fatal(markErr)
	}
	// repeatedFact 是幂等写入后的时间，用于比较首次事实未变化。
	var repeatedFact string
	// queryErr 是读取重复求花事实后时间的本地查询错误。
	if queryErr := store.DB.QueryRowContext(ctx, `SELECT flower_requested_at FROM orders WHERE order_id='f0'`).Scan(&repeatedFact); queryErr != nil {
		t.Fatal(queryErr)
	}
	if repeatedFact != firstFact || firstFact == "" {
		t.Fatal("首次事实被覆盖")
	}
	// markErr 应拒绝跨账号写入，不能把零行更新伪报成功。
	if markErr := store.AccountTasks.MarkOrderFlowerRequested(ctx, "other", "f0"); markErr == nil {
		t.Fatal("跨账号写入被放行")
	}
	// claimed 和 claimErr 模拟另一个订单已发送但未收口的运行，占用本身禁止自动接管。
	claimed, claimErr := store.AccountTasks.ClaimRun(ctx, AccountTaskRun{RunKey: "flower:flower:f1", CookieID: "flower", TaskType: "auto_flower", TargetID: "f1"}, time.Now().Unix())
	if claimErr != nil || !claimed {
		t.Fatal(claimErr)
	}
	candidates, candidateErr = store.AccountTasks.DueAutoFlowerOrderIDs(ctx, "flower", 5)
	if candidateErr != nil || len(candidates) != 0 {
		t.Fatalf("未知运行被重放 candidates=%v err=%v", candidates, candidateErr)
	}
	// canceled 和 cancel 是执行前取消的本地查询生命周期。
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	// queryErr 应保留数据库取消，不能把部分结果当完整成功。
	if _, queryErr := store.AccountTasks.DueAutoFlowerOrderIDs(canceled, "flower", 5); queryErr == nil {
		t.Fatal("取消查询被当作成功")
	}
}

package engine

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
	"xianyu-go/internal/db"
)

// TestTokenRiskPersistentBoundaries 使用 t 的本地账号验证冷却、重建后硬阻断、成功清除和数据库错误。
func TestTokenRiskPersistentBoundaries(t *testing.T) {
	// account、store、cleanup 是不触网的账号与临时库。
	account, _, store, cleanup := newRunAccount(t, &fakeRunMtop{token: "local"})
	defer cleanup()
	// ctx、now 固定本地操作上下文与时间基准。
	ctx := context.Background()
	// now 不依赖真实等待即可验证冷却边界。
	now := time.Now().Truncate(time.Second)
	// message、err 检查无记录放行。
	message, err := account.tokenRiskBlockMessage(ctx, now)
	if err != nil || message != "" {
		t.Fatalf("空记录异常: %v", err)
	}
	// first 是首次风险持久化结果。
	first, err := account.recordTokenRiskFailure(ctx, now)
	if err != nil || first.Fails != 1 || first.HardBlocked || first.NextTryAt != now.Add(tokenRiskCooldown).Unix() {
		t.Fatalf("首次风控异常: %v", err)
	}
	message, err = account.tokenRiskBlockMessage(ctx, now)
	if err != nil || !strings.Contains(message, "30 分钟") {
		t.Fatalf("冷却未阻断: %v", err)
	}
	message, err = account.tokenRiskBlockMessage(ctx, now.Add(tokenRiskCooldown))
	if err != nil || message != "" {
		t.Fatalf("冷却边界未允许一次重试: %v", err)
	}
	// rebuilt 共享同一仓储模拟进程或账号实例重建，不触网。
	rebuilt := New(Config{CookieID: "cid", Store: store, MTop: &fakeRunMtop{token: "local"}})
	// second 在冷却后记录第二次，不能被实例重建归零。
	second, err := rebuilt.recordTokenRiskFailure(ctx, now.Add(tokenRiskCooldown))
	if err != nil || second.Fails != 2 || !second.HardBlocked {
		t.Fatalf("第二次未硬阻断: %v", err)
	}
	if message, err = rebuilt.tokenRiskBlockMessage(ctx, now.Add(24*time.Hour)); err != nil || message == "" {
		t.Fatal("硬阻断不应随时间解除")
	}
	// token、tokenErr 检查被阻断时不调用假客户端的 Token 请求。
	token, _, tokenErr := rebuilt.refreshToken(ctx)
	if token != "" || tokenErr == nil {
		t.Fatal("硬阻断仍获取了Token")
	}
	// repeated 不得继续增加已硬阻断的计数。
	repeated, err := rebuilt.recordTokenRiskFailure(ctx, now.Add(time.Hour))
	if err != nil || repeated != second {
		t.Fatal("硬阻断被重复改写")
	}
	if err = rebuilt.clearTokenRiskBlock(ctx); err != nil {
		t.Fatal(err)
	}
	if message, err = rebuilt.tokenRiskBlockMessage(ctx, now); err != nil || message != "" {
		t.Fatal("成功清除失败")
	}
	if err = store.TokenRisks.Save(ctx, db.AccountTokenRisk{CookieID: "cid", Fails: 1, NextTryAt: now.Add(-time.Second).Unix()}); err != nil {
		t.Fatal(err)
	}
	token, _, tokenErr = rebuilt.refreshToken(ctx)
	if tokenErr != nil || token != "local" {
		t.Fatalf("成功Token路径失败: %v", tokenErr)
	}
	// found、readErr 验证成功路径已删除旧风险事实。
	if _, found, readErr := store.TokenRisks.Get(ctx, "cid"); readErr != nil || found {
		t.Fatal("成功Token未清除阻断")
	}
	// cancelCtx、cancel 验证取消不能被未装配或有库分支吞掉。
	cancelCtx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = rebuilt.tokenRiskBlockMessage(cancelCtx, now); !errors.Is(err, context.Canceled) {
		t.Fatalf("取消未传播: %v", err)
	}
	if _, err = rebuilt.recordTokenRiskFailure(cancelCtx, now); !errors.Is(err, context.Canceled) {
		t.Fatalf("写入取消未传播: %v", err)
	}
	if err = rebuilt.clearTokenRiskBlock(cancelCtx); !errors.Is(err, context.Canceled) {
		t.Fatalf("清除取消未传播: %v", err)
	}
	if _, err = store.DB.ExecContext(ctx, `DROP TABLE account_token_risk`); err != nil {
		t.Fatal(err)
	}
	if _, err = rebuilt.tokenRiskBlockMessage(ctx, now); err == nil {
		t.Fatal("读库错误不得放行")
	}
	if _, err = rebuilt.recordTokenRiskFailure(ctx, now); err == nil {
		t.Fatal("读取失败不得覆盖历史")
	}
	if err = rebuilt.clearTokenRiskBlock(ctx); err == nil {
		t.Fatal("删除失败不得假称成功")
	}
}

// TestTokenRiskPrepareRunStopsBeforeRenewal 使用 t 验证启动阻断位于所有续期与 Token 请求之前。
func TestTokenRiskPrepareRunStopsBeforeRenewal(t *testing.T) {
	// account、handler、store、cleanup 是本地运行夹具与续期观察器。
	account, handler, store, cleanup := newRunAccount(t, &fakeRunMtop{token: "local"})
	defer cleanup()
	// ctx、cancel 为账号生命周期提供取消与收束责任。
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// err 是保存本地硬阻断失败的原因。
	if err := store.TokenRisks.Save(ctx, db.AccountTokenRisk{CookieID: "cid", Fails: 2, HardBlocked: true}); err != nil {
		t.Fatal(err)
	}
	// connect、err 是准备运行的结果，阻断不能被解释为允许连接。
	connect, err := account.connection.prepareRun(ctx, cancel)
	if err != nil || connect || handler.refresh != 0 {
		t.Fatalf("启动越过风控: connect=%v err=%v", connect, err)
	}
	if account.RuntimeStatus().State != RuntimeVerificationRequired {
		t.Fatal("阻断状态不可见")
	}
}

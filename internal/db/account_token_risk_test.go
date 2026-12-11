package db

import (
	"context"
	"errors"
	"testing"
)

// TestAccountTokenRisksLifecycle 使用 t 的临时 SQLite 验证无记录、更新、清除、取消和账号删除。
func TestAccountTokenRisksLifecycle(t *testing.T) {
	// store、cleanup 拥有临时连接池与关闭责任。
	store, cleanup := newTestDB(t)
	defer cleanup()
	// cookieID 是具备外键归属的测试账号。
	_, cookieID := seedAccount(t, store)
	// ctx 是仅用于本地数据库操作的预算。
	ctx := context.Background()
	// risk、found、err 验证空记录不误判为阻断。
	risk, found, err := store.TokenRisks.Get(ctx, cookieID)
	if err != nil || found {
		t.Fatalf("空记录查询异常: %v", err)
	}
	risk = AccountTokenRisk{CookieID: cookieID, Fails: 1, LastFailedAt: 100, NextTryAt: 1900}
	if err = store.TokenRisks.Save(ctx, risk); err != nil {
		t.Fatal(err)
	}
	risk.Fails = 2
	risk.HardBlocked = true
	risk.NextTryAt = 0
	if err = store.TokenRisks.Save(ctx, risk); err != nil {
		t.Fatal(err)
	}
	// saved 是再次查询的硬阻断事实，必须保留次数与时间。
	saved, found, err := store.TokenRisks.Get(ctx, cookieID)
	if err != nil || !found || saved != risk {
		t.Fatalf("阻断事实未保存: %v", err)
	}
	// cancelCtx、cancel 验证取消不得隐式清除事实。
	cancelCtx, cancel := context.WithCancel(ctx)
	cancel()
	if err = store.TokenRisks.Clear(cancelCtx, cookieID); !errors.Is(err, context.Canceled) {
		t.Fatalf("取消未传播: %v", err)
	}
	if err = store.TokenRisks.Clear(ctx, cookieID); err != nil {
		t.Fatal(err)
	}
	if err = store.TokenRisks.Clear(ctx, cookieID); err != nil {
		t.Fatal(err)
	}
	if _, found, err = store.TokenRisks.Get(ctx, cookieID); err != nil || found {
		t.Fatal("幂等清除失败")
	}
	if err = store.TokenRisks.Save(ctx, AccountTokenRisk{}); err == nil {
		t.Fatal("空账号应拒绝")
	}
	if err = store.TokenRisks.Save(ctx, AccountTokenRisk{CookieID: cookieID, Fails: -1}); err == nil {
		t.Fatal("负次数应拒绝")
	}
	if err = store.TokenRisks.Save(ctx, risk); err != nil {
		t.Fatal(err)
	}
	if _, err = store.DB.ExecContext(ctx, `DELETE FROM cookies WHERE id=?`, cookieID); err != nil {
		t.Fatal(err)
	}
	if _, found, err = store.TokenRisks.Get(ctx, cookieID); err != nil || found {
		t.Fatal("账号删除未级联阻断")
	}
}

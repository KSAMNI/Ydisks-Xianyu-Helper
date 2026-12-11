package account

import (
	"context"
	"errors"
	"testing"
	"xianyu-go/internal/db"
)

// TestRestartTokenRiskUserOnly 使用 t 的禁用账号验证自动保留、用户解除、取消与数据库失败；不启动平台请求。
func TestRestartTokenRiskUserOnly(t *testing.T) {
	// manager、store、cleanup 提供本地管理器与临时库所有权。
	manager, store, cleanup := newManagerWithAccount(t, "risk-account", "unb=local;")
	defer cleanup()
	// ctx 是仅用于本地操作的生命周期。
	ctx := context.Background()
	// err 表示禁用账号失败，夹具必须保持无平台运行。
	if err := store.Cookies.SetStatus(ctx, "risk-account", false); err != nil {
		t.Fatal(err)
	} // err 是禁用本地账号失败。
	// risk 保存用户解除之前的硬阻断。
	risk := db.AccountTokenRisk{CookieID: "risk-account", Fails: 2, HardBlocked: true}
	// err 表示硬阻断写入失败，不能以未保存的记录继续断言。
	if err := store.TokenRisks.Save(ctx, risk); err != nil {
		t.Fatal(err)
	} // err 是保存本地阻断失败。
	if err := manager.Restart(ctx, "risk-account"); err != nil {
		t.Fatal(err)
	} // err 是自动重启失败。
	if _, found, err := store.TokenRisks.Get(ctx, "risk-account"); err != nil || !found {
		t.Fatal("自动重启清除了阻断")
	} // found、err 检查自动路径保留。
	// cancelCtx、cancel 验证用户取消不能提前解除。
	cancelCtx, cancel := context.WithCancel(ctx)
	cancel()
	// err 表示用户重启取消结果，取消不得解除持久化阻断。
	if err := manager.RestartForUser(cancelCtx, "risk-account"); !errors.Is(err, context.Canceled) {
		t.Fatalf("取消异常: %v", err)
	} // err 是取消的重启结果。
	if _, found, err := store.TokenRisks.Get(ctx, "risk-account"); err != nil || !found {
		t.Fatal("取消操作解除了阻断")
	} // found、err 检查取消保留。
	if err := manager.RestartForUser(ctx, "risk-account"); err != nil {
		t.Fatal(err)
	} // err 是用户解除与重启失败。
	if _, found, err := store.TokenRisks.Get(ctx, "risk-account"); err != nil || found {
		t.Fatal("用户重启未解除阻断")
	} // found、err 检查解除完成。
	if _, err := store.DB.ExecContext(ctx, `DROP TABLE account_token_risk`); err != nil {
		t.Fatal(err)
	} // err 是破坏本地夹具失败。
	if err := manager.RestartForUser(ctx, "risk-account"); !errors.Is(err, ErrRestartIncomplete) {
		t.Fatalf("解除失败未阻止重启: %v", err)
	} // err 是必须上报的半完成状态。
}

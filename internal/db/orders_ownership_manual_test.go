package db

import (
	"context"
	"errors"
	"testing"
)

// TestOwnershipApprovalRequiresSameUserAndPreservesDelivery 验证 t 中审批读取隔离、原子消费与已发货时间标记保留，不调用真实平台。
func TestOwnershipApprovalRequiresSameUserAndPreservesDelivery(t *testing.T) {
	// store、cleanup 是临时 SQLite 与连接释放责任。
	store, cleanup := newTestDB(t)
	defer cleanup()
	// userID、expected、options 是现有同用户错绑夹具和可信卖家已售事实。
	userID, expected, options := seedOwnershipRepair(t, store)
	// ctx 是当前审批本地事务生命周期。
	ctx := context.Background()
	// markErr 保存旧系统已发货事实，审批迁移绝不能抹掉它。
	if _, markErr := store.DB.ExecContext(ctx, `UPDATE orders SET system_shipped=1 WHERE order_id=?`, expected.OrderID); markErr != nil {
		t.Fatal(markErr)
	}
	// approval、saveErr 是明确同用户目标确认，绑定旧账号和版本。
	approval, saveErr := store.Orders.SaveOwnershipApproval(ctx, userID, expected.OrderID, options.CookieID)
	if saveErr != nil || approval.ExpectedVersion != expected.Version {
		t.Fatalf("approval=%+v err=%v", approval, saveErr)
	}
	// hidden、found、readErr 验证其他用户看不到确认身份。
	hidden, found, readErr := store.Orders.GetOwnershipApproval(ctx, userID+100, expected.OrderID)
	if readErr != nil || found || hidden != (OwnershipApproval{}) {
		t.Fatal("审批跨用户泄漏")
	}
	// recoverErr 是真实卖家事实核验后的原子审批消费结果。
	if recoverErr := store.Orders.RecoverApprovedOwnership(ctx, userID, options.CookieID, expected, options); recoverErr != nil {
		t.Fatal(recoverErr)
	}
	// order、orderErr 是迁移后的订单，旧发货标记和时间保留，旧聊天目标清空。
	order, orderErr := store.Orders.Get(ctx, expected.OrderID)
	if orderErr != nil || order.CookieID != options.CookieID || !order.SystemShipped || order.CompletedAt != "old-completed" || order.ChatID != "" {
		t.Fatalf("preservation err=%v", orderErr)
	}
	// kind 是原子保存的合法修复审计类型，供售出台账只读关联。
	var kind string
	// auditErr 是合法人工修复类型读取失败，审计必须与迁移一起提交。
	if auditErr := store.DB.QueryRowContext(ctx, `SELECT repair_kind FROM order_ownership_repairs WHERE order_id=?`, expected.OrderID).Scan(&kind); auditErr != nil || kind != "manual_approved" {
		t.Fatalf("audit kind=%s err=%v", kind, auditErr)
	}
	// repeatErr 是已经消费的审批重放，必须失败且不能再改变归属。
	if repeatErr := store.Orders.RecoverApprovedOwnership(ctx, userID, options.CookieID, expected, options); !errors.Is(repeatErr, ErrOwnershipApprovalStale) {
		t.Fatalf("repeat=%v", repeatErr)
	}
}

// TestOwnershipApprovalStaleFailsClosed 验证 t 中旧版本必须回滚审批迁移，原归属不变。
func TestOwnershipApprovalStaleFailsClosed(t *testing.T) {
	// store、cleanup 是本地数据库夹具和清理责任。
	store, cleanup := newTestDB(t)
	defer cleanup()
	// userID、expected、options 是同用户归属与真实卖家字段夹具。
	userID, expected, options := seedOwnershipRepair(t, store)
	// ctx 是本次本地事务生命周期。
	ctx := context.Background()
	// saveErr 是绑定旧归属版本的明确人工审批写入结果。
	if _, saveErr := store.Orders.SaveOwnershipApproval(ctx, userID, expected.OrderID, options.CookieID); saveErr != nil {
		t.Fatal(saveErr)
	}
	// stale 是确认后客户端错误沿用的旧版本，必须失败关闭。
	stale := expected
	stale.Version++
	// recoverErr 是携带错误版本的审批消费，必须拒绝且不产生部分迁移。
	if recoverErr := store.Orders.RecoverApprovedOwnership(ctx, userID, options.CookieID, stale, options); !errors.Is(recoverErr, ErrOwnershipApprovalStale) {
		t.Fatalf("stale=%v", recoverErr)
	}
	// snapshot、readErr 是失败事务后的原始订单归属，必须保持未迁移。
	snapshot, readErr := store.Orders.FindOwnership(ctx, userID, expected.OrderID)
	if readErr != nil || snapshot != expected {
		t.Fatalf("rollback=%+v err=%v", snapshot, readErr)
	}
}

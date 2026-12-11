package adapter

import (
	"context"
	"errors"

	orderapp "xianyu-go/internal/application/orders"
	"xianyu-go/internal/db"
)

// FindOrderOwnership 为 userID 查询 orderID 的非敏感归属，包括软删除记录；跨用户结果不会暴露旧账号身份。
func (r OrderRepository) FindOrderOwnership(ctx context.Context, userID int64, orderID string) (orderapp.RefreshOwnership, error) {
	// snapshot、err 保存数据库的最小归属视图与错误，不读取凭证或地址。
	snapshot, err := r.store.Orders.FindOwnership(ctx, userID, orderID)
	if err != nil {
		return orderapp.RefreshOwnership{}, NormalizeOrderError(err)
	}
	return orderapp.RefreshOwnership{OrderID: snapshot.OrderID, CookieID: snapshot.CookieID, ItemID: snapshot.ItemID, BuyerID: snapshot.BuyerID,
		Version: snapshot.Version, Deleted: snapshot.Deleted, Owned: snapshot.Owned}, nil
}

// RecoverSoldOwnership 将应用层已授权的 expected 归属修正转换为数据库原子事务；options 只包含已售平台事实。
// userID 与 cookieID 必须在事务内再次复核，已知副作用与并发冲突转换为可展示的恢复拒绝，其他错误原样返回。
func (r OrderRepository) RecoverSoldOwnership(ctx context.Context, userID int64, cookieID string, expected orderapp.RefreshOwnership, options orderapp.UpsertOptions) error {
	// err 保存数据库原子修复结果，数据库错误不会被伪装为普通成功。
	err := r.store.Orders.RecoverSoldOwnership(ctx, userID, cookieID,
		db.OrderOwnership{OrderID: expected.OrderID, CookieID: expected.CookieID, ItemID: expected.ItemID, BuyerID: expected.BuyerID,
			Version: expected.Version, Deleted: expected.Deleted, Owned: expected.Owned},
		db.OrderUpsertOpts{CookieID: cookieID, ItemID: options.ItemID, BuyerID: options.BuyerID, CreatedAt: options.CreatedAt,
			OrderStatus: options.OrderStatus, Quantity: options.Quantity, Amount: options.Amount, ReceiverName: options.ReceiverName,
			ReceiverPhone: options.ReceiverPhone, ReceiverAddr: options.ReceiverAddress, ReceiverCity: options.ReceiverCity, IsBargain: options.IsBargain,
			PlatformSnapshot: options.PlatformSnapshot})
	if errors.Is(err, db.ErrOrderRecoveryUnsafe) || errors.Is(err, db.ErrOrderConflict) {
		return orderapp.ErrSoldRecoveryUnsafe
	}
	return NormalizeOrderError(err)
}

// SaveOwnershipApproval 为 r 将 userID 对 orderID/targetCookieID 的明确确认转换为应用模型，ctx 控制事务。
func (r OrderRepository) SaveOwnershipApproval(ctx context.Context, userID int64, orderID, targetCookieID string) (orderapp.OwnershipApproval, error) {
	// approval、saveErr 是同用户复核后的审批快照和写入失败原因。
	approval, saveErr := r.store.Orders.SaveOwnershipApproval(ctx, userID, orderID, targetCookieID)
	if errors.Is(saveErr, db.ErrOwnershipApprovalSameAccount) {
		return orderapp.OwnershipApproval{}, orderapp.ErrOwnershipApprovalSameAccount
	}
	if errors.Is(saveErr, db.ErrForbidden) {
		return orderapp.OwnershipApproval{}, orderapp.ErrOwnershipApprovalTargetForbidden
	}
	return orderapp.OwnershipApproval{OrderID: approval.OrderID, TargetCookieID: approval.TargetCookieID, ApprovedAt: approval.ApprovedAt}, NormalizeOrderError(saveErr)
}

// FindOwnershipApproval 为 r 读取 userID 对 orderID 的确认；ctx 控制查询，不返回旧版本或凭证。
func (r OrderRepository) FindOwnershipApproval(ctx context.Context, userID int64, orderID string) (orderapp.OwnershipApproval, bool, error) {
	// approval、found、readErr 是本地确认快照、存在性和数据库读取结果。
	approval, found, readErr := r.store.Orders.GetOwnershipApproval(ctx, userID, orderID)
	return orderapp.OwnershipApproval{OrderID: approval.OrderID, TargetCookieID: approval.TargetCookieID, ApprovedAt: approval.ApprovedAt}, found, NormalizeOrderError(readErr)
}

// DeleteOwnershipApproval 为 r 撤销 userID 的 orderID 确认，ctx 控制写入，重复撤销幂等。
func (r OrderRepository) DeleteOwnershipApproval(ctx context.Context, userID int64, orderID string) error {
	return NormalizeOrderError(r.store.Orders.DeleteOwnershipApproval(ctx, userID, orderID))
}

// RecoverApprovedOwnership 为 r 将真实已售核验的 expected/options 交给数据库原子审批消费；ctx 控制事务。
func (r OrderRepository) RecoverApprovedOwnership(ctx context.Context, userID int64, cookieID string, expected orderapp.RefreshOwnership, options orderapp.UpsertOptions) error {
	// recoverErr 是审批迁移结果，未知结果或并发冲突不能伪装成成功。
	recoverErr := r.store.Orders.RecoverApprovedOwnership(ctx, userID, cookieID,
		db.OrderOwnership{OrderID: expected.OrderID, CookieID: expected.CookieID, ItemID: expected.ItemID, BuyerID: expected.BuyerID, Version: expected.Version, Deleted: expected.Deleted, Owned: expected.Owned},
		db.OrderUpsertOpts{CookieID: cookieID, ItemID: options.ItemID, BuyerID: options.BuyerID, CreatedAt: options.CreatedAt, OrderStatus: options.OrderStatus, Quantity: options.Quantity, Amount: options.Amount, ReceiverName: options.ReceiverName, ReceiverPhone: options.ReceiverPhone, ReceiverAddr: options.ReceiverAddress, ReceiverCity: options.ReceiverCity, IsBargain: options.IsBargain, PlatformSnapshot: options.PlatformSnapshot})
	if errors.Is(recoverErr, db.ErrOwnershipApprovalStale) {
		return orderapp.ErrOwnershipApprovalStale
	}
	if errors.Is(recoverErr, db.ErrOrderRecoveryUnsafe) || errors.Is(recoverErr, db.ErrOrderConflict) {
		return orderapp.ErrSoldRecoveryUnsafe
	}
	return NormalizeOrderError(recoverErr)
}

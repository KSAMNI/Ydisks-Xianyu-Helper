package runtime

import (
	"context"
	orderapp "xianyu-go/internal/application/orders"
)

// ApproveOwnership 将 ctx、userID、orderID、targetCookieID 传到固定审批服务，返回非敏感确认与错误。
func (transport ordersTransport) ApproveOwnership(ctx context.Context, userID int64, orderID, targetCookieID string) (orderapp.OwnershipApproval, error) {
	return transport.services.OwnershipApprovals.Approve(ctx, userID, orderID, targetCookieID)
}

// RevokeOwnership 用 ctx 预算撤销 userID 的 orderID 确认，返回应用错误。
func (transport ordersTransport) RevokeOwnership(ctx context.Context, userID int64, orderID string) error {
	return transport.services.OwnershipApprovals.Revoke(ctx, userID, orderID)
}

// GetOwnershipApproval 用 ctx 查询 userID 的 orderID 确认，返回记录、存在标记与应用错误。
func (transport ordersTransport) GetOwnershipApproval(ctx context.Context, userID int64, orderID string) (orderapp.OwnershipApproval, bool, error) {
	return transport.services.OwnershipApprovals.Get(ctx, userID, orderID)
}

// SendReviewGift 将 ctx、userID、orderID 传给共享幂等赠品服务，返回本次执行摘要与错误。
func (transport ordersTransport) SendReviewGift(ctx context.Context, userID int64, orderID string) (orderapp.ReviewGiftOutcome, error) {
	return transport.services.ReviewGift.SendReviewGift(ctx, userID, orderID)
}

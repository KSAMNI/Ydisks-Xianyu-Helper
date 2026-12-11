package server

import (
	"context"
	"errors"
	orderapp "xianyu-go/internal/application/orders"
)

// ApproveOwnership 在旧订单适配器夹具收到 ctx/userID/orderID/targetCookieID 新动作时明确拒绝，避免未配置成功。
func (f orderAdapterPortFake) ApproveOwnership(ctx context.Context, userID int64, orderID, targetCookieID string) (orderapp.OwnershipApproval, error) {
	return orderapp.OwnershipApproval{}, errors.New("旧夹具未配置审批动作")
}

// RevokeOwnership 在 ctx/userID/orderID 新动作被误调用时返回明确错误。
func (f orderAdapterPortFake) RevokeOwnership(ctx context.Context, userID int64, orderID string) error {
	return errors.New("旧夹具未配置审批动作")
}

// GetOwnershipApproval 对 ctx/userID/orderID 未配置查询返回错误，不把不存在当正常结果。
func (f orderAdapterPortFake) GetOwnershipApproval(ctx context.Context, userID int64, orderID string) (orderapp.OwnershipApproval, bool, error) {
	return orderapp.OwnershipApproval{}, false, errors.New("旧夹具未配置审批动作")
}

// SendReviewGift 对 ctx/userID/orderID 未配置发送返回错误，不产生虚假的成功摘要。
func (f orderAdapterPortFake) SendReviewGift(ctx context.Context, userID int64, orderID string) (orderapp.ReviewGiftOutcome, error) {
	return orderapp.ReviewGiftOutcome{}, errors.New("旧夹具未配置赠品动作")
}

// ApproveOwnership 把 ctx、userID、orderID、targetCookieID 转交测试组合根的审批服务，返回实际结果。
func (transport testOrdersTransport) ApproveOwnership(ctx context.Context, userID int64, orderID, targetCookieID string) (orderapp.OwnershipApproval, error) {
	return transport.services.OwnershipApprovals.Approve(ctx, userID, orderID, targetCookieID)
}

// RevokeOwnership 把 ctx、userID、orderID 转交测试组合根的撤销服务。
func (transport testOrdersTransport) RevokeOwnership(ctx context.Context, userID int64, orderID string) error {
	return transport.services.OwnershipApprovals.Revoke(ctx, userID, orderID)
}

// GetOwnershipApproval 把 ctx、userID、orderID 转交测试组合根，返回确认及存在标记。
func (transport testOrdersTransport) GetOwnershipApproval(ctx context.Context, userID int64, orderID string) (orderapp.OwnershipApproval, bool, error) {
	return transport.services.OwnershipApprovals.Get(ctx, userID, orderID)
}

// SendReviewGift 把 ctx、userID、orderID 转交测试组合根的赠品服务，返回真实取得执行权的摘要。
func (transport testOrdersTransport) SendReviewGift(ctx context.Context, userID int64, orderID string) (orderapp.ReviewGiftOutcome, error) {
	return transport.services.ReviewGift.SendReviewGift(ctx, userID, orderID)
}

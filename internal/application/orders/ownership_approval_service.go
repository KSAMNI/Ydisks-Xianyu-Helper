package orders

import (
	"context"
	"errors"
	"strings"
)

// ErrOwnershipApprovalSameAccount 表示目标就是当前归属，不需要改挂。
var ErrOwnershipApprovalSameAccount = errors.New("目标账号已是订单当前归属账号")

// ErrOwnershipApprovalTargetForbidden 表示目标账号不属于操作者或不存在。
var ErrOwnershipApprovalTargetForbidden = errors.New("目标账号不存在或无权操作")

// OwnershipApproval 是面向已授权操作者的最小人工确认，不公开旧账号凭证或版本。
type OwnershipApproval struct {
	// OrderID 是已确认的平台订单号。
	OrderID string
	// TargetCookieID 是确认的同用户真实卖家账号。
	TargetCookieID string
	// ApprovedAt 是确认时间，单位 Unix 秒。
	ApprovedAt int64
}

// OwnershipApprovalRepository 由订单应用消费，只有本地身份查询和审批读写能力。
type OwnershipApprovalRepository interface {
	// SaveOwnershipApproval 为 userID 确认 orderID 到 targetCookieID，ctx 控制取消并在事务内复核同用户。
	SaveOwnershipApproval(ctx context.Context, userID int64, orderID, targetCookieID string) (OwnershipApproval, error)
	// FindOwnershipApproval 查询 userID 对 orderID 的确认，缺失 found=false，ctx 控制读取。
	FindOwnershipApproval(ctx context.Context, userID int64, orderID string) (OwnershipApproval, bool, error)
	// DeleteOwnershipApproval 撤销 userID 对 orderID 的确认，重复撤销成功，ctx 控制写入。
	DeleteOwnershipApproval(ctx context.Context, userID int64, orderID string) error
	// FindOrderOwnership 为 userID 查询 orderID 的非敏感归属，ctx 控制读取。
	FindOrderOwnership(ctx context.Context, userID int64, orderID string) (RefreshOwnership, error)
}

// OwnershipApprovalService 只记录明确确认；实际改挂必须等待目标账号真实已售同步证据。
type OwnershipApprovalService struct {
	// repository 保存同用户归属及审批的窄端口，不持有凭证或网络客户端。
	repository OwnershipApprovalRepository
}

// NewOwnershipApprovalService 使用 repository 构造本地审批服务，不启动任务。
func NewOwnershipApprovalService(repository OwnershipApprovalRepository) *OwnershipApprovalService {
	return &OwnershipApprovalService{repository: repository}
}

// Approve 为 s 记录 userID 对 orderID 改挂到 targetCookieID 的确认；ctx 控制写入，空目标或越权失败。
func (s *OwnershipApprovalService) Approve(ctx context.Context, userID int64, orderID, targetCookieID string) (OwnershipApproval, error) {
	if s == nil || s.repository == nil {
		return OwnershipApproval{}, errors.New("改挂确认依赖未初始化")
	}
	orderID, targetCookieID = strings.TrimSpace(orderID), strings.TrimSpace(targetCookieID)
	if userID <= 0 || orderID == "" {
		return OwnershipApproval{}, ErrNotFound
	}
	if targetCookieID == "" {
		return OwnershipApproval{}, ErrOwnershipApprovalTargetForbidden
	}
	return s.repository.SaveOwnershipApproval(ctx, userID, orderID, targetCookieID)
}

// Revoke 为 s 撤销 userID 名下 orderID 的确认；ctx 控制取消，不存在的确认幂等成功但越权订单不可操作。
func (s *OwnershipApprovalService) Revoke(ctx context.Context, userID int64, orderID string) error {
	if s == nil || s.repository == nil {
		return errors.New("改挂确认依赖未初始化")
	}
	orderID = strings.TrimSpace(orderID)
	if userID <= 0 || orderID == "" {
		return ErrNotFound
	}
	// ownership、readErr 是操作者可见归属与读取失败，越权不公开旧身份。
	ownership, readErr := s.repository.FindOrderOwnership(ctx, userID, orderID)
	if readErr != nil {
		return readErr
	}
	if !ownership.Owned {
		return ErrNotFound
	}
	return s.repository.DeleteOwnershipApproval(ctx, userID, orderID)
}

// Get 为 s 查询 userID 对 orderID 的确认；ctx 控制读取，越权及缺失均不返回审批身份。
func (s *OwnershipApprovalService) Get(ctx context.Context, userID int64, orderID string) (OwnershipApproval, bool, error) {
	if s == nil || s.repository == nil {
		return OwnershipApproval{}, false, errors.New("改挂确认依赖未初始化")
	}
	if userID <= 0 || strings.TrimSpace(orderID) == "" {
		return OwnershipApproval{}, false, ErrNotFound
	}
	return s.repository.FindOwnershipApproval(ctx, userID, strings.TrimSpace(orderID))
}

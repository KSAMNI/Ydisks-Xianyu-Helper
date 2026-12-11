package server

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	orderapp "xianyu-go/internal/application/orders"
	"xianyu-go/internal/auth"
)

// orderOwnershipApprovalRequest 是明确人工改挂确认请求，不接受客户端提供旧版本或已售证据。
type orderOwnershipApprovalRequest struct {
	// TargetCookieID 是同用户确认的真实卖家账号。
	TargetCookieID string `json:"target_cookie_id"`
}

// orderOwnershipApprovalResponse 是只含非敏感身份的审批 DTO。
type orderOwnershipApprovalResponse struct {
	// OrderID 是当前订单号。
	OrderID string `json:"order_id"`
	// TargetCookieID 是操作者确认的目标账号。
	TargetCookieID string `json:"target_cookie_id"`
	// ApprovedAt 是确认 Unix 秒时间。
	ApprovedAt int64 `json:"approved_at"`
}

// orderOwnershipApprovalViewResponse 用明确可空字段区分未确认与已确认。
type orderOwnershipApprovalViewResponse struct {
	// Approval 是当前确认，未确认时显式返回 null。
	Approval *orderOwnershipApprovalResponse `json:"approval"`
}

// orderOwnershipRevokeResponse 是重复撤销也成功的具名响应。
type orderOwnershipRevokeResponse struct {
	// Success 表示本地确认已撤销，不表示发生平台或订单迁移。
	Success bool `json:"success"`
}

// writeOwnershipError 将 approvalErr 映射为统一 HTTP 错误，w 不输出存储秘密或错误载荷。
func writeOwnershipError(w http.ResponseWriter, approvalErr error) {
	switch {
	case errors.Is(approvalErr, orderapp.ErrNotFound):
		writeErr(w, http.StatusNotFound, "订单不存在")
	case errors.Is(approvalErr, orderapp.ErrOwnershipApprovalTargetForbidden), errors.Is(approvalErr, orderapp.ErrForbidden):
		writeErr(w, http.StatusNotFound, "目标账号不存在或无权操作")
	case errors.Is(approvalErr, orderapp.ErrOwnershipApprovalSameAccount):
		writeErr(w, http.StatusBadRequest, "目标账号已是订单当前归属账号")
	case errors.Is(approvalErr, orderapp.ErrOwnershipApprovalStale):
		writeErr(w, http.StatusConflict, "改挂确认已失效，请重新确认")
	default:
		writeErr(w, http.StatusInternalServerError, "操作改挂确认失败")
	}
}

// approveOrderOwnership 为 s 解析 r 的明确目标并调用审批应用，w 只返回具名最小确认 DTO。
func (s *Server) approveOrderOwnership(w http.ResponseWriter, r *http.Request) {
	// request 是操作者确认的目标，不包含平台凭证。
	var request orderOwnershipApprovalRequest
	// decodeErr 是明确审批请求的 JSON 解析失败，格式错误不进入应用事务。
	if decodeErr := decodeJSON(r, &request); decodeErr != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	// session 是经过路由鉴权的当前用户身份。
	session := auth.SessionFromContext(r.Context())
	// approval、approvalErr 是应用保存的审批与业务失败原因。
	approval, approvalErr := s.orders().ApproveOwnership(r.Context(), session.UserID, chi.URLParam(r, "order_id"), request.TargetCookieID)
	if approvalErr != nil {
		writeOwnershipError(w, approvalErr)
		return
	}
	writeJSON(w, http.StatusOK, orderOwnershipApprovalResponse{OrderID: approval.OrderID, TargetCookieID: approval.TargetCookieID, ApprovedAt: approval.ApprovedAt})
}

// revokeOrderOwnership 为 s 撤销 r 指定订单的人工确认，w 返回幂等成功，不修改订单本身。
func (s *Server) revokeOrderOwnership(w http.ResponseWriter, r *http.Request) {
	// session 是请求鉴权后的操作者身份。
	session := auth.SessionFromContext(r.Context())
	// revokeErr 是本地审批撤销结果，不存在的审批幂等成功。
	if revokeErr := s.orders().RevokeOwnership(r.Context(), session.UserID, chi.URLParam(r, "order_id")); revokeErr != nil {
		writeOwnershipError(w, revokeErr)
		return
	}
	writeJSON(w, http.StatusOK, orderOwnershipRevokeResponse{Success: true})
}

// getOrderOwnershipApproval 为 s 查询 r 的订单确认，w 显式返回 approval:null 或最小审批 DTO。
func (s *Server) getOrderOwnershipApproval(w http.ResponseWriter, r *http.Request) {
	// session 是登录操作者，应用层继续核对确认归属。
	session := auth.SessionFromContext(r.Context())
	// approval、found、readErr 是同用户审批信息、存在性和读取失败。
	approval, found, readErr := s.orders().GetOwnershipApproval(r.Context(), session.UserID, chi.URLParam(r, "order_id"))
	if readErr != nil {
		writeOwnershipError(w, readErr)
		return
	}
	// response 是明确可空的运输模型，不直接序列化应用或数据库模型。
	var response orderOwnershipApprovalViewResponse
	if found {
		response.Approval = &orderOwnershipApprovalResponse{OrderID: approval.OrderID, TargetCookieID: approval.TargetCookieID, ApprovedAt: approval.ApprovedAt}
	}
	writeJSON(w, http.StatusOK, response)
}

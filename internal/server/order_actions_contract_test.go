package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	orderapp "xianyu-go/internal/application/orders"
)

// orderActionsContractPort 是真实 HTTP 测试的应用端口，明确只允许约定订单，不伪造平台调用。
type orderActionsContractPort struct {
	// orderAdapterPortFake 提供与当前用例无关的旧订单方法，未配置的新动作不会静默成功。
	orderAdapterPortFake
}

// ApproveOwnership 对 p 的 ctx/userID/orderID/targetCookieID 校验后返回最小确认，空身份不成功。
func (p orderActionsContractPort) ApproveOwnership(ctx context.Context, userID int64, orderID, targetCookieID string) (orderapp.OwnershipApproval, error) {
	if userID <= 0 || orderID != "contract-order" {
		return orderapp.OwnershipApproval{}, orderapp.ErrNotFound
	}
	if targetCookieID != "seller" {
		return orderapp.OwnershipApproval{}, orderapp.ErrOwnershipApprovalTargetForbidden
	}
	return orderapp.OwnershipApproval{OrderID: orderID, TargetCookieID: targetCookieID, ApprovedAt: 123}, nil
}

// RevokeOwnership 对 p 的 ctx/userID/orderID 明确返回撤销结果，未知订单不成功。
func (p orderActionsContractPort) RevokeOwnership(ctx context.Context, userID int64, orderID string) error {
	if userID <= 0 || orderID != "contract-order" {
		return orderapp.ErrNotFound
	}
	return nil
}

// GetOwnershipApproval 对 p 的 ctx/userID/orderID 返回约定最小确认，missing 表示无确认。
func (p orderActionsContractPort) GetOwnershipApproval(ctx context.Context, userID int64, orderID string) (orderapp.OwnershipApproval, bool, error) {
	if userID <= 0 {
		return orderapp.OwnershipApproval{}, false, orderapp.ErrNotFound
	}
	if orderID == "missing" {
		return orderapp.OwnershipApproval{}, false, nil
	}
	return orderapp.OwnershipApproval{OrderID: orderID, TargetCookieID: "seller", ApprovedAt: 123}, true, nil
}

// SendReviewGift 对 p 的 ctx/userID/orderID 返回实际执行摘要，handled 明确拒绝重复发送。
func (p orderActionsContractPort) SendReviewGift(ctx context.Context, userID int64, orderID string) (orderapp.ReviewGiftOutcome, error) {
	if userID <= 0 {
		return orderapp.ReviewGiftOutcome{}, orderapp.ErrNotFound
	}
	if orderID == "handled" {
		return orderapp.ReviewGiftOutcome{}, orderapp.ErrReviewGiftAlreadySent
	}
	return orderapp.ReviewGiftOutcome{Started: 1, Queued: true}, nil
}

// TestOrderActionsContract 验证四个新增 operation 的真实 Router、鉴权、具名响应和 OpenAPI 契约；t 管理隔离服务。
func TestOrderActionsContract(t *testing.T) {
	// server、store、cleanup 是本地 HTTP 夹具和连接清理责任，不访问真实平台。
	server, _, cleanup := newTestServer(t)
	defer cleanup()
	server.applications.orders = orderActionsContractPort{}
	// handler 是包含真实鉴权和版本化路由的 Router。
	handler := server.Router()
	// cookie 是夹具管理员登录会话，只用于本地请求。
	cookie := loginHelper(t, handler)
	// scenarios 是需登记真实响应的所有新增 operation，status 同时覆盖错误和可空查询。
	scenarios := []struct {
		// method、path、body 定位当前请求；status 是预期 HTTP 状态。
		method, path, body string
		// status 是当前请求的正确传输状态。
		status int
	}{
		{http.MethodPut, "/api/v1/orders/contract-order/ownership-approval", `{"target_cookie_id":"seller"}`, 200},
		{http.MethodGet, "/api/v1/orders/contract-order/ownership-approval", "", 200},
		{http.MethodGet, "/api/v1/orders/missing/ownership-approval", "", 200},
		{http.MethodDelete, "/api/v1/orders/contract-order/ownership-approval", "", 200},
		{http.MethodPost, "/api/v1/orders/contract-order/review-gift", "", 200},
		{http.MethodPost, "/api/v1/orders/handled/review-gift", "", 409},
		{http.MethodPut, "/api/v1/orders/contract-order/ownership-approval", `{"target_cookie_id":"other"}`, 404},
		{http.MethodPut, "/api/v1/orders/contract-order/ownership-approval", `{`, 400},
	}
	// scenario 是当前新增路由的真实 HTTP 请求场景。
	for _, scenario := range scenarios {
		// request 是登录请求，包含真实 Router 所需的路径和 JSON 内容类型。
		request := httptest.NewRequest(scenario.method, scenario.path, strings.NewReader(scenario.body))
		request.Header.Set("Content-Type", "application/json")
		request.AddCookie(cookie)
		// response 收集真实 handler 的状态、响应头和正文。
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != scenario.status {
			t.Fatalf("%s %s status=%d body=%s", scenario.method, scenario.path, response.Code, response.Body.String())
		}
		if scenario.status == http.StatusOK {
			assertOpenAPISuccessResponse(t, request, response)
		} else {
			assertOpenAPIResponse(t, request, response)
		}
	}
}

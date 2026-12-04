package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	automationapp "xianyu-go/internal/application/automation"
)

// manualRunPortStub 是可编程的人工触发应用端口替身，用于覆盖 handler 的状态码映射。
type manualRunPortStub struct {
	// sent 是预设的实际发送数量。
	sent int
	// err 是预设的执行失败原因。
	err error
	// gotUserID 是最近一次调用收到的用户标识。
	gotUserID int64
	// gotRuleID 是最近一次调用收到的规则标识。
	gotRuleID int64
	// gotOrderID 是最近一次调用收到的订单号。
	gotOrderID string
	// calls 记录端口被调用的次数，用于确认请求解码失败不会触达用例层。
	calls int
}

// Run 返回预设结果并记录调用参数。
func (stub *manualRunPortStub) Run(_ context.Context, userID, ruleID int64, orderID string) (int, error) {
	stub.calls++
	stub.gotUserID, stub.gotRuleID, stub.gotOrderID = userID, ruleID, orderID
	return stub.sent, stub.err
}

// manualRunRequest 使用管理员会话向人工触发接口发送请求并返回记录器与请求。
func manualRunRequest(t *testing.T, handler http.Handler, sessionCookie *http.Cookie, body string) (*httptest.ResponseRecorder, *http.Request) {
	t.Helper()
	// request 是发往被测处理器的模拟 POST 请求，正文为当前场景的 JSON 载荷。
	request := httptest.NewRequest(http.MethodPost, "/api/v1/automation-runs/manual", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(sessionCookie)
	// recorder 记录被测处理器写出的响应，用于断言状态码与统一错误正文。
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder, request
}

// TestAutomationManualRunContract 验证人工触发成功响应的真实 Router 契约，供 OpenAPI 成功覆盖使用。
func TestAutomationManualRunContract(t *testing.T) {
	// srv、_、cleanup 分别是当前测试独占的真实 Server、测试数据库和资源释放函数。
	srv, _, cleanup := newTestServer(t)
	defer cleanup()
	// stub 是返回成功结果的端口替身，避免契约测试触发真实平台调用。
	stub := &manualRunPortStub{sent: 2}
	srv.applications.automationManualRun = stub
	// handler 是当前测试使用的完整 chi Router。
	handler := srv.Router()
	// sessionCookie 是管理员登录会话，人工触发必须携带登录态。
	sessionCookie := loginHelper(t, handler)
	// recorder、request 分别是真实响应与用于契约校验的请求。
	recorder, request := manualRunRequest(t, handler, sessionCookie, `{"rule_id":7,"order_id":"order-1"}`)
	assertOpenAPISuccessResponse(t, request, recorder)
	// response 保存解析出的成功响应 DTO。
	var response manualRuleRunResponse
	// 响应体必须是 handler 写出的具名 DTO，解析失败即契约破坏。
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("解析响应失败: %v", err)
	}
	if !response.Success || response.Sent != 2 || response.Message != "已发送 2 条" {
		t.Fatalf("响应不符合预期: %+v", response)
	}
	if stub.calls != 1 || stub.gotRuleID != 7 || stub.gotOrderID != "order-1" || stub.gotUserID <= 0 {
		t.Fatalf("端口调用参数不符合预期: %+v", stub)
	}
}

// TestAutomationManualRunErrorMapping 覆盖请求解码、输入校验、归属缺失与冲突错误的状态码映射。
func TestAutomationManualRunErrorMapping(t *testing.T) {
	// srv、_、cleanup 分别是当前测试独占的真实 Server、测试数据库和资源释放函数。
	srv, _, cleanup := newTestServer(t)
	defer cleanup()
	// handler 是当前测试使用的完整 chi Router。
	handler := srv.Router()
	// sessionCookie 是管理员登录会话，所有场景都必须经过鉴权中间件。
	sessionCookie := loginHelper(t, handler)

	// invalidJSON 是请求体不是合法 JSON 的场景，必须在解码阶段被拒绝。
	invalidJSON, _ := manualRunRequest(t, handler, sessionCookie, `{"rule_id":`)
	if invalidJSON.Code != http.StatusBadRequest {
		t.Fatalf("非法 JSON 应返回 400, got %d body=%s", invalidJSON.Code, invalidJSON.Body.String())
	}
	// emptyOrder 是缺少订单号的场景，应用层会返回参数错误。
	emptyOrder, _ := manualRunRequest(t, handler, sessionCookie, `{"rule_id":7,"order_id":"   "}`)
	if emptyOrder.Code != http.StatusBadRequest {
		t.Fatalf("空订单号应返回 400, got %d body=%s", emptyOrder.Code, emptyOrder.Body.String())
	}
	// missingRule 是规则不存在或不属于当前用户的场景，适配器统一返回归属错误。
	missingRule, _ := manualRunRequest(t, handler, sessionCookie, `{"rule_id":999999,"order_id":"missing-order"}`)
	if missingRule.Code != http.StatusNotFound {
		t.Fatalf("规则不存在应返回 404, got %d body=%s", missingRule.Code, missingRule.Body.String())
	}

	// cases 保存由端口替身驱动的错误映射场景。
	cases := []struct {
		// name 是失败输出使用的场景名称。
		name string
		// err 是端口替身返回的错误。
		err error
		// wantStatus 是期望的 HTTP 状态码。
		wantStatus int
	}{
		{name: "规则类型不支持", err: automationapp.ErrManualRuleUnsupported, wantStatus: http.StatusBadRequest},
		{name: "重复触发", err: automationapp.ErrManualRuleActive, wantStatus: http.StatusConflict},
		{name: "其他执行失败", err: errors.New("发送卡密失败"), wantStatus: http.StatusInternalServerError},
	}
	// testCase 是当前待验证的错误映射场景，循环内直接使用每轮独立变量。
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			// srv、_、cleanup 分别是子测试独占的真实 Server、测试数据库和资源释放函数。
			srv, _, cleanup := newTestServer(t)
			defer cleanup()
			// stub 是返回当前场景错误的端口替身。
			stub := &manualRunPortStub{err: testCase.err}
			srv.applications.automationManualRun = stub
			// handler 是子测试使用的完整 chi Router。
			handler := srv.Router()
			// sessionCookie 是子测试的管理员登录会话。
			sessionCookie := loginHelper(t, handler)
			// recorder 是子测试的真实响应；请求体使用合法输入，确保错误来自端口。
			recorder, _ := manualRunRequest(t, handler, sessionCookie, `{"rule_id":7,"order_id":"order-1"}`)
			if recorder.Code != testCase.wantStatus {
				t.Fatalf("期望状态 %d, got %d body=%s", testCase.wantStatus, recorder.Code, recorder.Body.String())
			}
			if stub.calls != 1 {
				t.Fatalf("合法输入必须触达用例端口, calls=%d", stub.calls)
			}
		})
	}
}

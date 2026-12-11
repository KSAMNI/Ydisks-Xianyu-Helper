package mtop

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

// flowerLocalTransport 只把测试请求转发到本地 httptest，不允许真实平台出站。
type flowerLocalTransport struct {
	target *url.URL // 本地测试服务 URL。
}

// RoundTrip 将 request 克隆后改为本地目标，保留签名参数和正文供契约断言。
func (r flowerLocalTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	// clone 独立持有 URL，不修改 MTOP 原始请求。
	clone := request.Clone(request.Context())
	// target 保留原始接口路径和查询，但目标主机固定为 httptest。
	target := *request.URL
	target.Scheme, target.Host = r.target.Scheme, r.target.Host
	clone.URL = &target
	clone.Host = r.target.Host
	return http.DefaultTransport.RoundTrip(clone)
}

// TestRequireFlowerLocalHTTP 验证 orderId、接口版本、成功及三类阻断均只请求一次，不触发 Token 刷新。
func TestRequireFlowerLocalHTTP(t *testing.T) {
	// ret 是各个独立本地服务返回的成功或拒绝分类。
	for _, ret := range []string{"SUCCESS::调用成功", "FAIL_BIZ_BAD_REQUEST::当前订单不可求花", "FAIL_SYS_SESSION_EXPIRED::Session过期", "FAIL_SYS_TOKEN_EXOIRED::Token过期", "FAIL_SYS_USER_VALIDATE::RGV587_ERROR"} {
		// 子测试所有请求由 flowerLocalTransport 锁定本地服务。
		t.Run(ret, func(t *testing.T) {
			// calls 是本地 HTTP 请求次数，按同步请求返回后读取。
			calls := 0
			// server 是本地平台替身，w 和 request 用于响应和请求契约验证。
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
				calls++
				if request.URL.Query().Get("api") != "mtop.taobao.idlemessage.red.flower" || request.URL.Query().Get("v") != "1.0" {
					t.Error("求花接口或版本错误")
				}
				// err 是本地 HTTP 表单参数解析错误，不含凭证值。
				if err := request.ParseForm(); err != nil {
					t.Error(err)
				} // err 是本地表单解析错误。
				// data 是唯一平台业务参数，不包含评价、买家或凭证值。
				var data map[string]string
				// err 是单次求花 orderId JSON 解码错误。
				if err := json.Unmarshal([]byte(request.PostForm.Get("data")), &data); err != nil {
					t.Error(err)
				} // err 是业务参数解码错误。
				if len(data) != 1 || data["orderId"] != "order-local" {
					t.Error("求花 orderId 契约错误")
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"ret": []string{ret}, "data": map[string]any{}})
			}))
			defer server.Close()
			// target 是已知本地服务地址，解析不依赖外部 DNS。
			target, _ := url.Parse(server.URL)
			// client 仍使用生产构造器及独立账号 pacer，仅传输测试替身负责本地重定向。
			client := NewClient()
			client.HTTPClient = &http.Client{Transport: flowerLocalTransport{target: target}}
			client.Pacer = NewPacer()
			// result 和 requestErr 是一次完整 MTOP 求花操作的结果。
			result, requestErr := client.RequireFlower(WithBackgroundPacing(context.Background()), "_m_h5_tk=local_123; unb=local", "order-local")
			if calls != 1 {
				t.Fatalf("calls=%d want 1", calls)
			}
			if ret == "SUCCESS::调用成功" {
				if requestErr != nil || result == nil || !result.Success {
					t.Fatalf("未确认成功 err=%v", requestErr)
				}
			} else if requestErr == nil {
				t.Fatal("平台拒绝被当作成功")
			}
		})
	}
}

// TestRequireFlowerEmptyAndCanceled 验证空订单在本地拒绝，取消请求不发真实平台调用。
func TestRequireFlowerEmptyAndCanceled(t *testing.T) {
	// client 不包含任何可访问真实平台的有效凭证。
	client := NewClient()
	// err 是空订单标识的本地验证错误。
	if _, err := client.RequireFlower(context.Background(), "", " "); err == nil {
		t.Fatal("空订单未拒绝")
	} // err 是输入验证错误。
	// ctx 和 cancel 是调用前已取消的请求生命周期。
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	// err 是已取消请求的本地签名或取消错误，不允许真实平台出站。
	if _, err := client.RequireFlower(ctx, "", "local"); err == nil {
		t.Fatal("取消未返回错误")
	} // err 是取消或缺少本地签名错误。
}

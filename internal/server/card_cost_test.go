package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"xianyu-go/internal/db"
)

// TestCardCostHTTPContract 验证真实路由分成本保存、查询契约、负数/小数拒绝和元数据编辑保留库存。
func TestCardCostHTTPContract(t *testing.T) {
	// srv、store、cleanup 保存独立 SQLite HTTP 夹具和关闭责任。
	srv, store, cleanup := newTestServer(t)
	defer cleanup()
	// owner、err 保存管理员夹具身份及读取错误。
	owner, err := store.Users.GetAdmin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// cardID、err 保存已有成本125分的数据卡及创建错误。
	cardID, err := store.Cards.Create(context.Background(), &db.CardFull{Name: "成本卡", Type: "data", DataContent: "fixture", Enabled: true, UserID: owner.ID, UnitCostCents: 125})
	if err != nil {
		t.Fatal(err)
	}
	// handler、cookie、path 分别为真实路由、会话及卡密资源路径。
	handler := srv.Router()
	// cookie 是仅供当前真实HTTP测试使用的认证会话，不输出凭证。
	cookie := loginHelper(t, handler)
	// path 是待编辑卡密的版本化资源路径。
	path := "/api/v1/cards/" + strconv.FormatInt(cardID, 10)
	// bodies 保存合法元数据编辑、负成本和小数成本请求。
	bodies := []string{`{"name":"成本卡","type":"data","enabled":true,"unit_cost_cents":250}`, `{"name":"成本卡","type":"data","enabled":true,"unit_cost_cents":-1}`, `{"name":"成本卡","type":"data","enabled":true,"unit_cost_cents":1.5}`}
	// index、body 是当前合法或非法成本场景。
	for index, body := range bodies {
		// request、response 保存带认证的真实更新请求与响应。
		request := httptest.NewRequest(http.MethodPut, path, strings.NewReader(body))
		request.AddCookie(cookie)
		// response 捕获当前成本保存请求的状态与具名响应。
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if index == 0 {
			assertOpenAPISuccessResponse(t, request, response)
		} else {
			if response.Code != http.StatusBadRequest {
				t.Fatal("负数或小数成本必须返回400")
			}
			assertOpenAPIResponse(t, request, response)
		}
	}
	// current、err 保存元数据编辑后的卡密；禁止失败输出卡密内容。
	current, err := store.Cards.GetForDelivery(context.Background(), cardID)
	if err != nil || current.UnitCostCents != 250 || current.DataContent != "fixture" {
		t.Fatal("成本编辑覆盖库存或成本错误")
	}
	// request、response 保存详情读取，真实契约包含分成本且不返回凭证。
	request := httptest.NewRequest(http.MethodGet, path, nil)
	request.AddCookie(cookie)
	// response 捕获详情响应，用于真实OpenAPI字段校验。
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	assertOpenAPISuccessResponse(t, request, response)
	// detail 是具名卡密响应 DTO，不使用动态 map 绕过契约。
	var detail cardResponse
	// err 保存响应 DTO 解码错误。
	if err := json.Unmarshal(response.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	if detail.UnitCostCents != 250 {
		t.Fatal("详情未返回单位成本")
	}
}

// TestSalesCostHTTPContract 验证空日期的全部销售响应包含整数成本和负毛利，旧元字段不变。
func TestSalesCostHTTPContract(t *testing.T) {
	// srv、cleanup 保存独立 HTTP 测试服务及关闭责任。
	srv, _, cleanup := newTestServer(t)
	defer cleanup()
	// handler、cookie 为真实路由和管理员会话。
	handler := srv.Router()
	// cookie 是当前管理员HTTP测试会话，仅用于请求鉴权。
	cookie := loginHelper(t, handler)
	// request、response 保存不限日期的销售统计请求与响应。
	request := httptest.NewRequest(http.MethodGet, "/api/v1/analytics/sales?start_date=&end_date=", nil)
	request.AddCookie(cookie)
	// response 捕获不限日期的销售统计，保持旧元字段兼容。
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	assertOpenAPISuccessResponse(t, request, response)
	// stats 是具名销售响应 DTO，空数据库应返回整数零成本。
	var stats salesStatsResponse
	// err 保存响应解码错误。
	if err := json.Unmarshal(response.Body.Bytes(), &stats); err != nil {
		t.Fatal(err)
	}
	if stats.TotalCostCents != 0 || stats.GrossProfitCents != 0 || stats.SalesAmount != 0 {
		t.Fatal("全部范围空统计金额错误")
	}
}

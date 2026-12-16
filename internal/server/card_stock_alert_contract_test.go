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

// TestCardStockAlertThresholdHTTPContract 验证卡密库存告急阈值的创建、更新、省略保留、显式关闭和负数拒绝契约。
func TestCardStockAlertThresholdHTTPContract(t *testing.T) {
	// srv、store、cleanup 保存独立 SQLite HTTP 夹具和关闭责任。
	srv, store, cleanup := newTestServer(t)
	defer cleanup()
	// owner、err 保存管理员夹具身份及读取错误。
	owner, err := store.Users.GetAdmin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// cardID、err 保存初始阈值为 0 的数据卡及创建错误。
	cardID, err := store.Cards.Create(context.Background(), &db.CardFull{Name: "告急阈值卡", Type: "data", DataContent: "fixture", Enabled: true, UserID: owner.ID})
	if err != nil {
		t.Fatal(err)
	}
	// handler 是挂载真实路由的 HTTP 处理器。
	handler := srv.Router()
	// cookie 是仅供当前真实 HTTP 测试使用的认证会话，不输出凭证。
	cookie := loginHelper(t, handler)
	// path 是待编辑卡密的版本化资源路径。
	path := "/api/v1/cards/" + strconv.FormatInt(cardID, 10)
	// bodies 保存合法阈值保存、负数拒绝、省略保留和显式关闭请求。
	bodies := []string{
		`{"name":"告急阈值卡","type":"data","enabled":true,"stock_alert_threshold":10}`,
		`{"name":"告急阈值卡","type":"data","enabled":true,"stock_alert_threshold":-1}`,
		`{"name":"告急阈值卡","type":"data","enabled":true}`,
		`{"name":"告急阈值卡","type":"data","enabled":true,"stock_alert_threshold":0}`,
	}
	// index、body 是当前阈值保存场景。
	for index, body := range bodies {
		// request、response 保存带认证的真实更新请求与响应。
		request := httptest.NewRequest(http.MethodPut, path, strings.NewReader(body))
		request.AddCookie(cookie)
		// response 捕获当前阈值保存请求的状态与具名响应。
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if index == 1 {
			if response.Code != http.StatusBadRequest {
				t.Fatalf("负数阈值必须返回400，got %d", response.Code)
			}
			assertOpenAPIResponse(t, request, response)
			continue
		}
		if response.Code != http.StatusOK {
			t.Fatalf("合法阈值保存应返回200，got %d body=%s", response.Code, response.Body.String())
		}
		assertOpenAPISuccessResponse(t, request, response)
	}
	// current、err 保存显式关闭后的卡密；阈值应为 0 且库存正文未被覆盖。
	current, err := store.Cards.GetForDelivery(context.Background(), cardID)
	if err != nil || current.StockAlertThreshold != 0 || current.DataContent != "fixture" {
		t.Fatalf("阈值编辑结果异常: %+v err=%v", current, err)
	}
	// 再次写入阈值后读取详情确认返回字段。
	updateRequest := httptest.NewRequest(http.MethodPut, path, strings.NewReader(`{"name":"告急阈值卡","type":"data","enabled":true,"stock_alert_threshold":8}`))
	updateRequest.AddCookie(cookie)
	// updateResponse 捕获阈值写入响应。
	updateResponse := httptest.NewRecorder()
	handler.ServeHTTP(updateResponse, updateRequest)
	if updateResponse.Code != http.StatusOK {
		t.Fatalf("阈值写入失败: %d", updateResponse.Code)
	}
	assertOpenAPISuccessResponse(t, updateRequest, updateResponse)
	// detailRequest、detailResponse 保存详情读取请求与响应。
	detailRequest := httptest.NewRequest(http.MethodGet, path, nil)
	detailRequest.AddCookie(cookie)
	// detailResponse 捕获详情响应，用于真实 OpenAPI 字段校验。
	detailResponse := httptest.NewRecorder()
	handler.ServeHTTP(detailResponse, detailRequest)
	assertOpenAPISuccessResponse(t, detailRequest, detailResponse)
	// detail 是具名卡密响应 DTO。
	var detail cardResponse
	// err 保存详情响应体反序列化为卡密响应 DTO 的 JSON 错误；失败时终止用例。
	if err := json.Unmarshal(detailResponse.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	if detail.StockAlertThreshold != 8 {
		t.Fatalf("详情未返回库存告急阈值: %+v", detail)
	}
	// createRequest、createResponse 保存带阈值的卡密创建请求与响应。
	createRequest := httptest.NewRequest(http.MethodPost, "/api/v1/cards", strings.NewReader(`{"name":"阈值卡","type":"text","text_content":"内容","enabled":true,"stock_alert_threshold":7}`))
	createRequest.AddCookie(cookie)
	// createResponse 捕获创建响应。
	createResponse := httptest.NewRecorder()
	handler.ServeHTTP(createResponse, createRequest)
	if createResponse.Code != http.StatusOK {
		t.Fatalf("创建带阈值卡密失败: %d body=%s", createResponse.Code, createResponse.Body.String())
	}
	assertOpenAPISuccessResponse(t, createRequest, createResponse)
	// created 保存创建接口返回的新卡密标识。
	var created mutationIDResponse
	// err 保存创建响应体反序列化为标识 DTO 的 JSON 错误；失败时终止用例。
	if err := json.Unmarshal(createResponse.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	// createdCard、createdErr 保存新建卡密的持久化结果。
	createdCard, createdErr := store.Cards.GetForDelivery(context.Background(), created.ID)
	if createdErr != nil || createdCard.StockAlertThreshold != 7 {
		t.Fatalf("创建阈值未持久化: %+v err=%v", createdCard, createdErr)
	}
}

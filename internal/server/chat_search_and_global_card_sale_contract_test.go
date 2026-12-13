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

// TestChatSearchAndAnchorContract 验证本地聊天搜索、会内搜索及锚点上下文切片接口的真实契约与鉴权边界。
func TestChatSearchAndAnchorContract(t *testing.T) {
	// srv 是装配真实仓储与路由的测试 HTTP 服务；store 是隔离 SQLite 存储；cleanup 负责关闭资源。
	srv, store, cleanup := newTestServer(t)
	defer cleanup()
	// ctx 是写入夹具与校验状态使用的根上下文。
	ctx := context.Background()
	// upsertErr 保存写入测试聊天会话摘要的错误。
	if upsertErr := store.Chats.UpsertSession(ctx, db.ChatSession{
		CookieID:      "acc1",
		ChatID:        "chat-search-1",
		BuyerID:       "buyer-search-1",
		BuyerName:     "青柠买家",
		ItemID:        "item-search-1",
		ItemTitle:     "会员月卡直充",
		LastMessage:   "请问多久发货",
		LastMessageAt: 1700000005000,
	}); upsertErr != nil {
		t.Fatalf("写入聊天会话夹具失败: %v", upsertErr)
	}
	// noteErr 保存写入买家备注夹具的错误。
	if _, noteErr := store.Chats.SaveBuyerNote(ctx, db.ChatBuyerNote{CookieID: "acc1", BuyerID: "buyer-search-1", Content: "老客户VIP备注"}); noteErr != nil {
		t.Fatalf("写入买家备注夹具失败: %v", noteErr)
	}
	// orderErr 保存写入关联订单夹具的错误，用于验证按订单号反查会话。
	if _, orderErr := store.DB.ExecContext(ctx, `INSERT INTO orders (order_id, item_id, buyer_id, order_status, cookie_id, receiver_name) VALUES ('ORD-TRACE-99','item-search-1','buyer-search-1','paid','acc1','张三收件')`); orderErr != nil {
		t.Fatalf("写入关联订单夹具失败: %v", orderErr)
	}
	// anchorID 记录中间目标消息的数据库主键，用于验证锚点上下文定位。
	var anchorID int64
	// index 表示写入历史消息的序号，用于构造可排序的时间戳与内容。
	for index := 1; index <= 5; index++ {
		// content 是当前消息正文，第 3 条包含唯一搜索关键词。
		content := "普通消息-" + strconv.Itoa(index)
		if index == 3 {
			content = "卡密核对关键字-XYZ7788"
		}
		// saved 是落库后的消息快照；saveErr 保存写入消息错误。
		saved, _, saveErr := store.Chats.SaveMessage(ctx, db.ChatSession{CookieID: "acc1", ChatID: "chat-search-1", BuyerID: "buyer-search-1", BuyerName: "青柠买家", ItemID: "item-search-1", ItemTitle: "会员月卡直充"}, db.ChatMessage{
			CookieID:    "acc1",
			ChatID:      "chat-search-1",
			MessageKey:  "msg-search-" + strconv.Itoa(index),
			Direction:   "incoming",
			SenderID:    "buyer-search-1",
			SenderName:  "青柠买家",
			MessageType: "text",
			Content:     content,
			Status:      "received",
			SentAt:      int64(1700000000000 + index*1000),
		}, false)
		if saveErr != nil {
			t.Fatalf("写入测试消息失败: %v", saveErr)
		}
		if index == 3 {
			anchorID = saved.ID
		}
	}
	// handler 是挂载完整中间件与路由的真实 HTTP 处理器。
	handler := srv.Router()
	// sessionCookie 是已认证管理员会话 Cookie。
	sessionCookie := loginHelper(t, handler)

	// searchReq 验证跨会话与消息正文的本地综合检索。
	searchReq := httptest.NewRequest(http.MethodGet, "/api/v1/chat/search?account_id=acc1&q=XYZ7788&scope=all", nil)
	searchReq.AddCookie(sessionCookie)
	// searchRec 保存综合检索响应。
	searchRec := httptest.NewRecorder()
	handler.ServeHTTP(searchRec, searchReq)
	assertOpenAPIRecordedSuccessResponse(t, searchReq, searchRec)
	// searchPayload 解析本地聊天搜索返回结构。
	var searchPayload struct {
		// Messages 是命中的消息记录列表。
		Messages []struct {
			// Message 是命中的消息摘要。
			Message struct {
				// ID 是消息主键。
				ID int64 `json:"id"`
			} `json:"message"`
			// Session 是消息所属会话摘要。
			Session struct {
				// BuyerNote 是关联返回的买家备注。
				BuyerNote string `json:"buyer_note"`
			} `json:"session"`
		} `json:"messages"`
	}
	// decodeErr 保存解析本地聊天搜索 JSON 响应的错误。
	if decodeErr := json.Unmarshal(searchRec.Body.Bytes(), &searchPayload); decodeErr != nil {
		t.Fatalf("解析聊天搜索响应失败: %v", decodeErr)
	}
	if len(searchPayload.Messages) != 1 || searchPayload.Messages[0].Message.ID != anchorID || searchPayload.Messages[0].Session.BuyerNote != "老客户VIP备注" {
		t.Fatalf("聊天搜索命中不符合预期: %s", searchRec.Body.String())
	}

	// orderSearchReq 验证通过订单号反查买家会话并校验 OpenAPI 响应。
	orderSearchReq := httptest.NewRequest(http.MethodGet, "/api/v1/chat/search?q=ORD-TRACE-99&scope=sessions", nil)
	orderSearchReq.AddCookie(sessionCookie)
	// orderSearchRec 保存订单号反查会话响应。
	orderSearchRec := httptest.NewRecorder()
	handler.ServeHTTP(orderSearchRec, orderSearchReq)
	assertOpenAPIRecordedSuccessResponse(t, orderSearchReq, orderSearchRec)
	if !strings.Contains(orderSearchRec.Body.String(), `"chat-search-1"`) {
		t.Fatalf("按订单号未反查到会话: %s", orderSearchRec.Body.String())
	}

	// convSearchReq 验证单会话内本地消息搜索接口。
	convSearchReq := httptest.NewRequest(http.MethodGet, "/api/v1/chat/messages/search?account_id=acc1&chat_id=chat-search-1&q=XYZ7788", nil)
	convSearchReq.AddCookie(sessionCookie)
	// convSearchRec 保存会内搜索响应。
	convSearchRec := httptest.NewRecorder()
	handler.ServeHTTP(convSearchRec, convSearchReq)
	assertOpenAPIRecordedSuccessResponse(t, convSearchReq, convSearchRec)
	if !strings.Contains(convSearchRec.Body.String(), "XYZ7788") {
		t.Fatalf("会内搜索未返回目标消息: %s", convSearchRec.Body.String())
	}

	// aroundReq 验证按锚点消息加载前后上下文窗口。
	aroundReq := httptest.NewRequest(http.MethodGet, "/api/v1/chat/messages?account_id=acc1&chat_id=chat-search-1&around_message_id="+strconv.FormatInt(anchorID, 10)+"&limit=3", nil)
	aroundReq.AddCookie(sessionCookie)
	// aroundRec 保存锚点消息窗口响应。
	aroundRec := httptest.NewRecorder()
	handler.ServeHTTP(aroundRec, aroundReq)
	assertOpenAPIResponse(t, aroundReq, aroundRec)
	if aroundRec.Code != http.StatusOK || !strings.Contains(aroundRec.Body.String(), `"anchor_message_id":`+strconv.FormatInt(anchorID, 10)) {
		t.Fatalf("锚点消息窗口响应不符合预期: status=%d body=%s", aroundRec.Code, aroundRec.Body.String())
	}

	// badCases 覆盖参数校验 400、越权账号 403 和不存在锚点 404 边界。
	badCases := []struct {
		// path 是请求路径与查询串。
		path string
		// wantStatus 是期望的 HTTP 状态码。
		wantStatus int
	}{
		{path: "/api/v1/chat/search?q=", wantStatus: http.StatusBadRequest},
		{path: "/api/v1/chat/search?q=abc&scope=invalid", wantStatus: http.StatusBadRequest},
		{path: "/api/v1/chat/search?q=abc&account_id=other-acc", wantStatus: http.StatusForbidden},
		{path: "/api/v1/chat/messages/search?account_id=acc1&chat_id=chat-search-1&q=", wantStatus: http.StatusBadRequest},
		{path: "/api/v1/chat/messages/search?account_id=other-acc&chat_id=chat-search-1&q=abc", wantStatus: http.StatusForbidden},
		{path: "/api/v1/chat/messages?account_id=acc1&chat_id=chat-search-1&around_message_id=bad", wantStatus: http.StatusBadRequest},
		{path: "/api/v1/chat/messages?account_id=acc1&chat_id=chat-search-1&around_message_id=999999", wantStatus: http.StatusNotFound},
	}
	// testCase 是当前待验证的错误边界请求。
	for _, testCase := range badCases {
		// req 是携带有效会话的边界请求。
		req := httptest.NewRequest(http.MethodGet, testCase.path, nil)
		req.AddCookie(sessionCookie)
		// rec 保存当前边界响应。
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != testCase.wantStatus {
			t.Fatalf("路径 %s 期望状态 %d，实际 %d: %s", testCase.path, testCase.wantStatus, rec.Code, rec.Body.String())
		}
	}
}

// TestGlobalCardSaleAndOrderSearchContract 验证全局卡密售出台账检索、导出与订单按卡密/买家筛选的真实契约。
func TestGlobalCardSaleAndOrderSearchContract(t *testing.T) {
	// fixture 是预置了卡密组与售出记录的测试夹具；cleanup 释放测试存储。
	fixture, cleanup := newSaleFixture(t)
	defer cleanup()
	// ctx 是补充关联会话与备注夹具使用的根上下文。
	ctx := context.Background()
	// sessionErr 保存写入买家会话昵称夹具的错误。
	if sessionErr := fixture.store.Chats.UpsertSession(ctx, db.ChatSession{
		CookieID: "acc1", ChatID: "chat-sale-buyer-1", BuyerID: "buyer-1", BuyerName: "卡密买家昵称", LastMessageAt: 1700000100000,
	}); sessionErr != nil {
		t.Fatalf("写入买家会话夹具失败: %v", sessionErr)
	}
	// noteErr 保存写入买家备注夹具的错误。
	if _, noteErr := fixture.store.Chats.SaveBuyerNote(ctx, db.ChatBuyerNote{CookieID: "acc1", BuyerID: "buyer-1", Content: "台账核对VIP"}); noteErr != nil {
		t.Fatalf("写入买家备注夹具失败: %v", noteErr)
	}
	// updateErr 保存补充自动化运行标识与成本快照夹具的错误。
	if _, updateErr := fixture.store.DB.ExecContext(ctx, `UPDATE card_sale_records SET run_id = 88, cost_cents = 1550 WHERE order_id = 'order-sale'`); updateErr != nil {
		t.Fatalf("更新台账 run_id 和成本失败: %v", updateErr)
	}

	// listRec、listReq 保存全局卡密售出台账检索响应与请求。
	listRec, listReq := fixture.get("/api/v1/cards/sale-records?search=K1")
	assertOpenAPIRecordedSuccessResponse(t, listReq, listRec)
	if listRec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("全局售出台账缺少 no-store 响应头: %q", listRec.Header().Get("Cache-Control"))
	}
	// listPayload 解析全局售出台账返回结构。
	var listPayload struct {
		// Data 是命中的售出台账行。
		Data []struct {
			// Content 是卡密明文。
			Content string `json:"content"`
			// RunID 是关联自动化运行标识。
			RunID int64 `json:"run_id"`
			// CostCents 是消费时成本快照（分）。
			CostCents int64 `json:"cost_cents"`
			// BuyerName 是关联买家昵称。
			BuyerName string `json:"buyer_name"`
			// BuyerNote 是关联买家备注。
			BuyerNote string `json:"buyer_note"`
		} `json:"data"`
	}
	// decodeErr 保存解析全局售出台账 JSON 响应的错误。
	if decodeErr := json.Unmarshal(listRec.Body.Bytes(), &listPayload); decodeErr != nil {
		t.Fatalf("解析全局售出台账失败: %v", decodeErr)
	}
	if len(listPayload.Data) != 1 || listPayload.Data[0].Content != "K1" || listPayload.Data[0].RunID != 88 || listPayload.Data[0].CostCents != 1550 || listPayload.Data[0].BuyerName != "卡密买家昵称" || listPayload.Data[0].BuyerNote != "台账核对VIP" {
		t.Fatalf("全局售出台账溯源字段不符合预期: %s", listRec.Body.String())
	}

	// exportRec 保存全局售出台账 CSV 导出响应。
	exportRec, _ := fixture.get("/api/v1/cards/sale-records/export?search=K1")
	if exportRec.Code != http.StatusOK || exportRec.Header().Get("Cache-Control") != "no-store" || !strings.Contains(exportRec.Header().Get("Content-Type"), "text/csv") || !strings.Contains(exportRec.Body.String(), "K1") || !strings.Contains(exportRec.Body.String(), "卡密买家昵称") {
		t.Fatalf("全局台账 CSV 导出响应不符合预期: status=%d headers=%v body=%s", exportRec.Code, exportRec.Header(), exportRec.Body.String())
	}

	// orderByCardRec、orderByCardReq 验证订单列表按已发卡密反搜。
	orderByCardRec, orderByCardReq := fixture.get("/api/v1/orders?search=K1")
	assertOpenAPIResponse(t, orderByCardReq, orderByCardRec)
	if orderByCardRec.Code != http.StatusOK || !strings.Contains(orderByCardRec.Body.String(), `"order-sale"`) {
		t.Fatalf("订单按卡密内容反搜未命中目标订单: status=%d body=%s", orderByCardRec.Code, orderByCardRec.Body.String())
	}

	// orderByBuyerRec、orderByBuyerReq 验证订单列表按精确 buyer_id 筛选。
	orderByBuyerRec, orderByBuyerReq := fixture.get("/api/v1/orders?account_id=acc1&buyer_id=buyer-1")
	assertOpenAPIResponse(t, orderByBuyerReq, orderByBuyerRec)
	if orderByBuyerRec.Code != http.StatusOK || !strings.Contains(orderByBuyerRec.Body.String(), `"order-sale"`) {
		t.Fatalf("订单按 buyer_id 精确筛选未命中目标订单: status=%d body=%s", orderByBuyerRec.Code, orderByBuyerRec.Body.String())
	}

	// forbiddenOtherCardRec 验证跨用户卡密组筛选被拒绝。
	forbiddenOtherCardRec, _ := fixture.get("/api/v1/cards/sale-records?card_id=" + strconv.FormatInt(fixture.otherCardID, 10))
	if forbiddenOtherCardRec.Code != http.StatusForbidden {
		t.Fatalf("跨用户卡密组筛选期望 403，实际 %d", forbiddenOtherCardRec.Code)
	}
	// badCardIDRec 验证非法数值筛选参数返回 400。
	badCardIDRec, _ := fixture.get("/api/v1/cards/sale-records?card_id=0")
	if badCardIDRec.Code != http.StatusBadRequest {
		t.Fatalf("非法 card_id 筛选期望 400，实际 %d", badCardIDRec.Code)
	}
}

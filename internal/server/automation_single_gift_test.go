package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"xianyu-go/internal/db"
)

// TestAutomationRuleSingleGiftPerOrderAPI 验证“多件只发一份”能通过规则 API 写入并回读，且付款发货规则会被拒绝。
func TestAutomationRuleSingleGiftPerOrderAPI(t *testing.T) {
	// srv、store、cleanup 保存测试服务器、数据库和清理函数。
	srv, store, cleanup := newTestServer(t)
	defer cleanup()
	// ctx 控制测试卡密组的创建取消。
	ctx := context.Background()
	// cardID 保存赠品动作引用的文本卡密组。
	cardID, _ := store.Cards.Create(ctx, &db.CardFull{Name: "赠品库存", Type: "text", TextContent: "G", Enabled: true, UserID: 1})
	// h 是挂载全部路由的测试处理器。
	h := srv.Router()
	// cookie 是已登录管理员的会话 Cookie。
	cookie := loginHelper(t, h)

	// giftBody 是开启多件只发一份的评价赠品规则请求体。
	giftBody := `{"cookie_id":"acc1","trigger_type":"buyer_reviewed","enabled":true,"actions":[{"action_type":"send_card","card_id":` + itoa(cardID) + `,"delivery_count":1,"single_gift_per_order":true}]}`
	// giftRec 保存创建评价赠品规则的响应。
	giftRec := httptest.NewRecorder()
	// giftReq 是创建评价赠品规则的请求。
	giftReq := httptest.NewRequest(http.MethodPost, "/api/v1/automation-rules", strings.NewReader(giftBody))
	giftReq.AddCookie(cookie)
	h.ServeHTTP(giftRec, giftReq)
	if giftRec.Code != http.StatusOK {
		t.Fatalf("创建评价赠品规则 status=%d body=%s", giftRec.Code, giftRec.Body.String())
	}

	// listRec 保存规则列表响应，用于确认开关随响应 DTO 返回。
	listRec := httptest.NewRecorder()
	// listReq 是读取规则列表的请求。
	listReq := httptest.NewRequest(http.MethodGet, "/api/v1/automation-rules", nil)
	listReq.AddCookie(cookie)
	h.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK || !strings.Contains(listRec.Body.String(), `"single_gift_per_order":true`) {
		t.Fatalf("规则响应未暴露多件只发一份 status=%d body=%s", listRec.Code, listRec.Body.String())
	}

	// paidBody 是在付款发货规则中误用该开关的请求体。
	paidBody := `{"cookie_id":"acc1","trigger_type":"order_paid","enabled":true,"actions":[{"action_type":"send_card","card_id":` + itoa(cardID) + `,"delivery_count":1,"single_gift_per_order":true}]}`
	// paidRec 保存付款发货规则的创建响应。
	paidRec := httptest.NewRecorder()
	// paidReq 是尝试在付款发货规则中开启该开关的请求。
	paidReq := httptest.NewRequest(http.MethodPost, "/api/v1/automation-rules", strings.NewReader(paidBody))
	paidReq.AddCookie(cookie)
	h.ServeHTTP(paidRec, paidReq)
	if paidRec.Code != http.StatusBadRequest || !strings.Contains(paidRec.Body.String(), "多件只发一份") {
		t.Fatalf("付款发货规则应被拒绝 status=%d body=%s", paidRec.Code, paidRec.Body.String())
	}
}

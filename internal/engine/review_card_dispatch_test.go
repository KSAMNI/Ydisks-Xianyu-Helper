package engine

import (
	"context"
	"sync"
	"testing"

	"xianyu-go/internal/automation"
)

// reviewCapturingHandler 记录评价卡片的分类事实、聊天入库与自动化任务，供分发测试断言。
type reviewCapturingHandler struct {
	// recordingHandler 复用既有的聊天记录能力，保持与普通消息路径一致。
	recordingHandler
	// mu 保护评价事实与自动化任务切片，测试断言可能与其他回调并发。
	mu sync.Mutex
	// facts 保存收到的评价分类事实。
	facts []ReviewCardFact
	// tasks 保存收到的自动化任务。
	tasks []automation.Task
}

// HandleReviewCard 记录一次评价卡片处理结果；task 为空表示未进入自动化。
func (h *reviewCapturingHandler) HandleReviewCard(_ context.Context, fact ReviewCardFact, task *automation.Task) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.facts = append(h.facts, fact)
	if task != nil {
		h.tasks = append(h.tasks, *task)
	}
	return nil
}

// HandleSystemEvent 记录引擎直接投递的系统事件，避免评价卡片被静默丢弃。
func (h *reviewCapturingHandler) HandleSystemEvent(_ context.Context, task automation.Task) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.tasks = append(h.tasks, task)
	return nil
}

// reviewCardEnvelope 构造一条真实形状的买家评价系统卡片（stage10，contentType 26）。
func reviewCardEnvelope() map[string]any {
	return map[string]any{
		"1": map[string]any{
			"2": "62904549781@goofish",
			"10": map[string]any{
				"reminderContent": "[我完成了评价]",
				"reminderTitle":   "我完成了评价",
				"senderUserId":    "buyer-1",
				"reminderUrl":     "fleamarket://message_chat?itemId=1063217820795&peerUserId=buyer-1&sid=62904549781",
				"extJson":         `{"updateKey":"62904549781:3310145690545023994:10:BUYER_RATE_SELLER:26","contentType":"26"}`,
			},
		},
	}
}

// TestHandleMessage_ReviewCardStoredAndRecorded 验证评价卡片同时进入聊天记录、评价事实与自动化任务。
// 这是“聊天记录里区分清楚谁完成了评价”的核心链路：三者必须来自同一次分类结果。
func TestHandleMessage_ReviewCardStoredAndRecorded(t *testing.T) {
	// acc、_, _, cleanup 提供测试账号；处理器替换为记录评价卡片的实现。
	acc, _, _, cleanup := newAccountForTest(t)
	defer cleanup()
	defer acc.Stop()
	// h 是本用例的记录处理器。
	h := &reviewCapturingHandler{}
	acc.handler = h
	acc.handleMessage(reviewCardEnvelope())

	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.facts) != 1 {
		t.Fatalf("评价事实数量=%d want 1", len(h.facts))
	}
	// fact 是本次记录的评价分类事实。
	fact := h.facts[0]
	if fact.StageKey != "BUYER_RATE_SELLER" || fact.StageCode != "10" || fact.Actor != "buyer" {
		t.Fatalf("评价事实分类错误: %+v", fact)
	}
	if fact.OrderID != "3310145690545023994" || fact.FactKey == "" {
		t.Fatalf("评价事实缺少订单或去重键: %+v", fact)
	}
	if len(h.tasks) != 1 || h.tasks[0].TriggerType != automation.TriggerBuyerReviewed {
		t.Fatalf("评价自动化任务错误: %+v", h.tasks)
	}
	if len(h.chats) != 1 {
		t.Fatalf("评价卡片必须进入聊天记录: chats=%d", len(h.chats))
	}
	// chat 是入库的评价卡片消息，必须带可展示的评价分类。
	chat := h.chats[0]
	if chat.ReviewActor != "buyer" || chat.ReviewStage != "BUYER_RATE_SELLER" {
		t.Fatalf("聊天卡片缺少评价分类: %+v", chat)
	}
}

// TestHandleMessage_SellerReviewCardRecordedWithoutAutomation 验证本账号评价买家的卡片只记录事实与展示，不触发赠品。
func TestHandleMessage_SellerReviewCardRecordedWithoutAutomation(t *testing.T) {
	// acc、_, _, cleanup 提供测试账号。
	acc, _, _, cleanup := newAccountForTest(t)
	defer cleanup()
	defer acc.Stop()
	// h 是本用例的记录处理器。
	h := &reviewCapturingHandler{}
	acc.handler = h
	// envelope 是卖家评价买家（stage11）的系统卡片。
	envelope := reviewCardEnvelope()
	// notice 是卡片的通知字段容器，用于替换为卖家评价业务键。
	notice := envelope["1"].(map[string]any)["10"].(map[string]any)
	notice["extJson"] = `{"updateKey":"62904549781:5127465711018019837:11:SELLER_RATE_SELLER:26","contentType":"26"}`
	acc.handleMessage(envelope)

	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.facts) != 1 || h.facts[0].Actor != "seller" {
		t.Fatalf("卖家评价事实记录错误: %+v", h.facts)
	}
	if len(h.tasks) != 0 {
		t.Fatalf("卖家评价买家不得触发自动化任务: %+v", h.tasks)
	}
	if len(h.chats) != 1 || h.chats[0].ReviewActor != "seller" {
		t.Fatalf("卖家评价卡片必须入库并带评价方: %+v", h.chats)
	}
}

// TestHandleMessage_ReceiptConfirmCardDoesNotTriggerGift 回归验证买家确认收货卡片只推进订单完成，
// 不产生评价赠品任务：线上买家仅确认收货、未提交评价时平台就会推送该卡片。
func TestHandleMessage_ReceiptConfirmCardDoesNotTriggerGift(t *testing.T) {
	// acc、_, _, cleanup 提供测试账号。
	acc, _, _, cleanup := newAccountForTest(t)
	defer cleanup()
	defer acc.Stop()
	// h 是本用例的记录处理器。
	h := &reviewCapturingHandler{}
	acc.handler = h
	// envelope 是买家确认收货（阶段码 20、contentType 25）的真实卡片形状。
	envelope := map[string]any{
		"1": map[string]any{
			"2": "62904549781@goofish",
			"7": 1,
			"10": map[string]any{
				"reminderContent": "快给ta一个评价吧～",
				"reminderTitle":   "买家已确认收货",
				"senderUserId":    "buyer-4",
				"reminderUrl":     "fleamarket://order_detail?id=3310145690545023995&role=seller&sid=62904549781",
				"bizTag":          `{"taskName":"确认收货带评价_卖家"}`,
				"extJson":         `{"updateKey":"3310145690545023995:20:BUYER_CONFIRM_RATE_SELLER:74","contentType":"25"}`,
			},
		},
	}
	acc.handleMessage(envelope)

	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.facts) != 1 {
		t.Fatalf("确认收货事实数量=%d want 1", len(h.facts))
	}
	// fact 是本次记录的确认收货分类事实，必须明确标记“未证明买家已评价”。
	fact := h.facts[0]
	if fact.StageKey != "BUYER_CONFIRM_RATE_SELLER" || !fact.ConfirmWithReceipt || fact.BuyerReviewed {
		t.Fatalf("确认收货事实分类错误: %+v", fact)
	}
	if len(h.tasks) != 1 || h.tasks[0].TriggerType != automation.TriggerOrderCompleted {
		t.Fatalf("确认收货只能产生订单完成任务: %+v", h.tasks)
	}
	for /* task 是本次产生的自动化任务。 */ _, task := range h.tasks {
		if task.TriggerType == automation.TriggerBuyerReviewed {
			t.Fatalf("确认收货卡片不得产生评价赠品任务: %+v", task)
		}
	}
	if len(h.chats) != 1 || h.chats[0].ReviewStage != "BUYER_CONFIRM_RATE_SELLER" || h.chats[0].ReviewActor != "" {
		t.Fatalf("确认收货卡片必须入库且不带评价方: %+v", h.chats)
	}
}

package db

import (
	"context"
	"testing"
)

// TestOrderReviewFactsRecordIsIdempotent 验证评价事实按账号与去重键幂等写入，并保留首次结论。
func TestOrderReviewFactsRecordIsIdempotent(t *testing.T) {
	// store、cleanup 提供迁移后的 SQLite 测试数据库。
	store, cleanup := newTestDB(t)
	defer cleanup()
	// ctx 控制数据库操作生命周期。
	ctx := context.Background()
	// _, cookieID 是评价事实所属账号；本用例不需要用户标识。
	_, cookieID := seedAccount(t, store)
	// fact 是待写入的买家评价事实。
	fact := OrderReviewFact{
		CookieID: cookieID, OrderID: "3310145690545023994", ItemID: "1063217820795", ChatID: "62904549781",
		BuyerID: "2222315258815", StageKey: "BUYER_RATE_SELLER", StageCode: "10", Actor: "buyer",
		Outcome: ReviewFactOutcomeRecorded, FactKey: "ws:BUYER_RATE_SELLER:msg-1", Source: ReviewFactSourceWS,
		OccurredAt: "2026-12-05T10:00:00Z",
	}
	// inserted 表示首次写入是否成功；重复写入必须返回 false。
	inserted, recordErr := store.OrderReviewFacts.Record(ctx, fact)
	if recordErr != nil || !inserted {
		t.Fatalf("首次写入评价事实失败: inserted=%v err=%v", inserted, recordErr)
	}
	// duplicate 表示同一事实再次写入的结果；必须被冲突忽略且不覆盖既有结论。
	duplicate, duplicateErr := store.OrderReviewFacts.Record(ctx, fact)
	if duplicateErr != nil || duplicate {
		t.Fatalf("重复写入应被忽略: inserted=%v err=%v", duplicate, duplicateErr)
	}
	// facts 是读取到的评价事实列表。
	facts, listErr := store.OrderReviewFacts.ListByOrder(ctx, cookieID, "3310145690545023994")
	if listErr != nil {
		t.Fatalf("读取评价事实失败: %v", listErr)
	}
	if len(facts) != 1 || facts[0].Actor != "buyer" || facts[0].StageCode != "10" || facts[0].Outcome != ReviewFactOutcomeRecorded {
		t.Fatalf("评价事实内容错误: %+v", facts)
	}
}

// TestOrderReviewFactsRejectsInvalidInput 验证非法识别结果、非法来源与缺少去重键都被拒绝。
func TestOrderReviewFactsRejectsInvalidInput(t *testing.T) {
	// store、cleanup 提供迁移后的 SQLite 测试数据库。
	store, cleanup := newTestDB(t)
	defer cleanup()
	// ctx 控制数据库操作生命周期。
	ctx := context.Background()
	// cases 覆盖缺少账号、缺少去重键、非法结果与非法来源。
	cases := []struct {
		// name 是场景名称。
		name string
		// fact 是待写入的非法事实。
		fact OrderReviewFact
	}{
		{name: "缺少账号", fact: OrderReviewFact{FactKey: "k", Outcome: ReviewFactOutcomeRecorded, Source: ReviewFactSourceWS}},
		{name: "缺少去重键", fact: OrderReviewFact{CookieID: "acc", Outcome: ReviewFactOutcomeRecorded, Source: ReviewFactSourceWS}},
		{name: "非法识别结果", fact: OrderReviewFact{CookieID: "acc", FactKey: "k", Outcome: "unknown", Source: ReviewFactSourceWS}},
		{name: "非法来源", fact: OrderReviewFact{CookieID: "acc", FactKey: "k", Outcome: ReviewFactOutcomeRecorded, Source: "invalid-source"}},
	}
	// testCase 是当前待验证的非法输入。
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			// err 是非法输入写入返回的错误；非空表示被正确拒绝。
			if _, err := store.OrderReviewFacts.Record(ctx, testCase.fact); err == nil {
				t.Fatal("非法评价事实必须被拒绝")
			}
		})
	}
}

// TestChatMessagePersistsReviewClassification 验证评价卡片的评价方与业务键随消息一起持久化。
func TestChatMessagePersistsReviewClassification(t *testing.T) {
	// store、cleanup 提供迁移后的 SQLite 测试数据库。
	store, cleanup := newTestDB(t)
	defer cleanup()
	// ctx 控制数据库操作生命周期。
	ctx := context.Background()
	// _, cookieID 是评价卡片所属账号。
	_, cookieID := seedAccount(t, store)
	// session 是承载评价卡片的会话。
	session := ChatSession{CookieID: cookieID, ChatID: "62904549781", BuyerID: "buyer-1"}
	// message 是带评价分类的系统卡片消息。
	message := ChatMessage{
		MessageKey: "msg-review-1", Direction: "incoming", SenderID: "buyer-1", SenderName: "买家",
		MessageType: "system", Content: "[我完成了评价]", Status: "received", SentAt: 1700000000000,
		ReviewActor: "buyer", ReviewStage: "BUYER_RATE_SELLER",
	}
	// stored 是落库后的消息；inserted 表示是否首次插入。
	stored, inserted, saveErr := store.Chats.SaveMessage(ctx, session, message, false)
	if saveErr != nil || !inserted || stored == nil {
		t.Fatalf("保存评价卡片失败: inserted=%v err=%v", inserted, saveErr)
	}
	// loaded 是重新读取的消息，用于确认两个分类列已持久化。
	loaded, loadErr := store.Chats.GetMessageByKey(ctx, cookieID, "msg-review-1")
	if loadErr != nil {
		t.Fatalf("读取评价卡片失败: %v", loadErr)
	}
	if loaded.ReviewActor != "buyer" || loaded.ReviewStage != "BUYER_RATE_SELLER" {
		t.Fatalf("评价分类未持久化: %+v", loaded)
	}
}

// TestOrderReviewFactsManualIsNotPlatformReview 使用 t 验证人工来源不携带平台阶段或评价方证明。
func TestOrderReviewFactsManualIsNotPlatformReview(t *testing.T) {
	// store、cleanup 是临时库及关闭责任。
	store, cleanup := newTestDB(t)
	defer cleanup()
	// cookieID 是事实所属账号。
	_, cookieID := seedAccount(t, store)
	// ctx 控制本地查询生命周期。
	ctx := context.Background()
	// fact 是人工操作记录，刻意不填写任何平台阶段字段。
	fact := OrderReviewFact{CookieID: cookieID, OrderID: "manual-order", FactKey: "manual_review_gift:manual-order", Source: ReviewFactSourceManual, Outcome: ReviewFactOutcomeRecorded, Reason: "operator_confirmed_review_gift"}
	// inserted、err 是首次写入结果与数据库错误。
	inserted, err := store.OrderReviewFacts.Record(ctx, fact)
	if err != nil || !inserted {
		t.Fatalf("人工事实写入失败: %v", err)
	}
	// facts、readErr 用于核对来源与空平台证据。
	facts, readErr := store.OrderReviewFacts.ListByOrder(ctx, cookieID, fact.OrderID)
	if readErr != nil || len(facts) != 1 || facts[0].Source != ReviewFactSourceManual || facts[0].Actor != "" || facts[0].StageCode != "" || facts[0].StageKey != "" || facts[0].ConfirmWithReceipt {
		t.Fatalf("人工来源误造平台评价: %v", readErr)
	}
}

package db

import (
	"context"
	"fmt"
	"testing"
)

// TestBuyerNamePriorityAndWrites 验证提示语不能污染昵称，三条写入路径均遵守真实、脱敏、空值的优先级。
func TestBuyerNamePriorityAndWrites(t *testing.T) {
	// value 是当前应被拒绝的系统提示语。
	for _, value := range []string{"买家已拍下，待付款", "我已小刀，待刀成", "我已成功小刀，待发货", "交易关闭", "交易成功", "确认收货", "完成评价", "退款成功", "[卡片]", "【交易】"} {
		if !IsSystemReminderName(value) || NormalizeBuyerName(value) != "" || ShouldReplaceBuyerName("真实昵称", value) {
			t.Fatalf("系统文案被接受: %s", value)
		}
	}
	if !IsMaskedBuyerName("a***b") || BuyerNamePriority("a***b") != 1 || NormalizeBuyerName(" Alice ") != "Alice" || !ShouldReplaceBuyerName("[订单]", "a***b") || ShouldReplaceBuyerName("Alice", "a***b") || !ShouldReplaceBuyerName("Alice", "Bob") || ShouldReplaceBuyerName("a***b", "c***d") {
		t.Fatal("昵称优先级错误")
	}
	// store、owner 是具有用户归属的测试数据；owner 仅供精确读取。
	store, owner := chatSearchFixture(t)
	// ctx 是全部本地写入共用的上下文。
	ctx := context.Background()
	// write 是当前要验证的昵称写入方式。
	for _, write := range []string{"upsert", "identity", "message"} {
		// nameIndex、incoming 是当前昵称输入及其唯一消息序号。
		for nameIndex, incoming := range []string{"", "买家已拍下，待付款", "a***b", "Bob"} {
			// writeErr 保存当前写入路径的数据库错误。
			var writeErr error
			switch write {
			case "upsert":
				writeErr = store.Chats.UpsertSession(ctx, ChatSession{CookieID: "a", ChatID: "chat", BuyerName: incoming})
			case "identity":
				writeErr = store.Chats.UpdateSessionIdentity(ctx, "a", "chat", "", incoming, "")
			case "message":
				_, _, writeErr = store.Chats.SaveMessage(ctx, ChatSession{CookieID: "a", ChatID: "chat", BuyerName: incoming}, ChatMessage{MessageKey: fmt.Sprintf("name-%d", nameIndex), Direction: "incoming", MessageType: "text", Content: "text", SentAt: 600 + int64(nameIndex)}, false)
			}
			if writeErr != nil {
				t.Fatal(writeErr)
			}
			// session、readErr 是保护后的当前昵称快照。
			session, readErr := store.Chats.FindSession(ctx, owner, "a", "chat")
			// expected 是本轮应保留的真实昵称；每条路径结尾真实昵称可更新。
			expected := "Alice"
			if nameIndex == 3 {
				expected = "Bob"
			}
			if readErr != nil || session.BuyerName != expected {
				t.Fatalf("path=%s incoming=%q session=%+v err=%v", write, incoming, session, readErr)
			}
		}
		// resetErr 在进入下一写入路径前恢复共同基线。
		if resetErr := store.Chats.UpdateSessionIdentity(ctx, "a", "chat", "", "Alice", ""); resetErr != nil {
			t.Fatal(resetErr)
		}
	}
	// pollutedErr 模拟旧版本已经保存系统昵称的历史行。
	if _, pollutedErr := store.DB.ExecContext(ctx, `UPDATE chat_sessions SET buyer_name='我已小刀，待刀成' WHERE cookie_id='a'`); pollutedErr != nil {
		t.Fatal(pollutedErr)
	}
	// repairErr 是脱敏昵称修复旧系统污染值的写入结果。
	if repairErr := store.Chats.UpdateSessionIdentity(ctx, "a", "chat", "", "x***y", ""); repairErr != nil {
		t.Fatal(repairErr)
	}
	// repaired、readErr 是修复后昵称。
	repaired, readErr := store.Chats.FindSession(ctx, owner, "a", "chat")
	if readErr != nil || repaired.BuyerName != "x***y" {
		t.Fatalf("repaired=%+v err=%v", repaired, readErr)
	}
	// newErr 是首次建行系统文案归一化结果。
	if newErr := store.Chats.UpsertSession(ctx, ChatSession{CookieID: "a", ChatID: "empty", BuyerName: "待发货"}); newErr != nil {
		t.Fatal(newErr)
	}
	// empty、emptyErr 是首次写入的安全空昵称。
	empty, emptyErr := store.Chats.FindSession(ctx, owner, "a", "empty")
	if emptyErr != nil || empty.BuyerName != "" {
		t.Fatalf("empty=%+v err=%v", empty, emptyErr)
	}
}

package chat

import (
	"context"
	"testing"
)

// TestBuyerNameSystemReminderBoundary 验证实时系统提示不进入会话昵称，完整昵称保留，消息正文不因昵称归一化丢失。
func TestBuyerNameSystemReminderBoundary(t *testing.T) {
	// store、cleanup 是领域聊天独立数据库及关闭函数。
	store, cleanup := chatTestStore(t)
	defer cleanup()
	// ctx 是本地领域操作上下文。
	ctx := context.Background()
	// owner、ownerErr 是测试账号所属用户。
	owner, ownerErr := store.Users.GetByUsername(ctx, "owner")
	if ownerErr != nil {
		t.Fatal(ownerErr)
	}
	// service 是只使用本地仓储的领域聊天服务。
	service := New(store)
	// value 是当前应被拒绝的系统提示或脱敏昵称。
	for _, value := range []string{"买家已拍下，待付款", "我已小刀，待刀成", "我已成功小刀，待发货", "交易关闭", "退款成功", "[未知卡片]", "a***b"} {
		if ValidNickname(value) {
			t.Fatalf("提示被接受为完整昵称: %s", value)
		}
	}
	// incoming 是真实昵称的首次聊天消息。
	incoming := Incoming{AccountID: "account-1", ChatID: "name-chat", BuyerID: "buyer", BuyerName: "真实昵称", Text: "你好", MessageID: "name-1"}
	// saveErr 是真实消息落库结果。
	if _, _, saveErr := service.RecordIncoming(ctx, incoming); saveErr != nil {
		t.Fatal(saveErr)
	}
	incoming.BuyerName = "我已成功小刀，待发货"
	incoming.Text = "我已成功小刀，待发货"
	incoming.MessageID = "name-2"
	// message、inserted、saveErr 是提示正文落库结果，正文仍须可展示。
	message, inserted, saveErr := service.RecordIncoming(ctx, incoming)
	if saveErr != nil || !inserted || message.Content != incoming.Text {
		t.Fatalf("message=%+v inserted=%v err=%v", message, inserted, saveErr)
	}
	// session、findErr 是数据库保护后的会话昵称。
	session, findErr := store.Chats.FindSession(ctx, owner.ID, "account-1", "name-chat")
	if findErr != nil || session.BuyerName != "真实昵称" {
		t.Fatalf("session=%+v err=%v", session, findErr)
	}
}

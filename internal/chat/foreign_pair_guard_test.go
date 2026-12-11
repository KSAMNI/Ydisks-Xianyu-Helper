package chat

import (
	"context"
	"testing"

	"xianyu-go/internal/db"
)

// TestForeignSiblingChatRejectsDirtyCopyButAllowsMutualTrade 验证 t 中同用户第三方会话串写被拒绝，互拍仍允许且不删除历史。
func TestForeignSiblingChatRejectsDirtyCopyButAllowsMutualTrade(t *testing.T) {
	// store、cleanup 是本地 SQLite 和连接释放责任。
	store, cleanup := chatTestStore(t)
	defer cleanup()
	// ctx 是同用户本地归属查询的生命周期。
	ctx := context.Background()
	// owner、readErr 是测试账号的管理用户，不读取凭证。
	owner, readErr := store.Users.GetByUsername(ctx, "owner")
	if readErr != nil {
		t.Fatal(readErr)
	}
	// createErr 是同用户兄弟账号写入结果。
	if createErr := store.Cookies.CreateOwned(ctx, "sibling", "fixture", owner.ID); createErr != nil {
		t.Fatal(createErr)
	}
	// saveErr 是兄弟账号与第三方的会话证据，隐藏也参与归属判断。
	if saveErr := store.Chats.UpsertSession(ctx, db.ChatSession{CookieID: "sibling", ChatID: "shared", BuyerID: "external"}); saveErr != nil {
		t.Fatal(saveErr)
	}
	// service 是只有本地存储能力的聊天服务。
	service := New(store)
	// rejected、guardErr 是错误将第三方会话写成本账号对端为兄弟店的准入结果。
	rejected, guardErr := service.rejectForeignSiblingChat(ctx, "account-1", "self", "shared", "sibling-self")
	if guardErr != nil || !rejected {
		t.Fatalf("dirty rejected=%v err=%v", rejected, guardErr)
	}
	// updateErr 是兄弟会话对端变成本账号的互拍事实。
	if updateErr := store.Chats.UpsertSession(ctx, db.ChatSession{CookieID: "sibling", ChatID: "shared", BuyerID: "self"}); updateErr != nil {
		t.Fatal(updateErr)
	}
	rejected, guardErr = service.rejectForeignSiblingChat(ctx, "account-1", "self", "shared", "sibling-self")
	if guardErr != nil || rejected {
		t.Fatalf("mutual rejected=%v err=%v", rejected, guardErr)
	}
	// pageErr 是平台身份缺失时联系人页整体拒绝结果，不允许误隐藏所有会话。
	if _, pageErr := service.RecordConversationPage(ctx, "account-1", "", map[string]any{}); pageErr == nil {
		t.Fatal("缺失本账号平台身份仍刷新联系人")
	}
}

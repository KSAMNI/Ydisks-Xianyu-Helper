package adapter

import (
	"context"
	"errors"
	"testing"

	chatapp "xianyu-go/internal/application/chat"
	"xianyu-go/internal/db"
)

// TestChatSearchRepositoryIntegration 验证真实本地仓储通过应用服务完成搜索、备注列表和锚点切片，不注入任何平台端口。
func TestChatSearchRepositoryIntegration(t *testing.T) {
	// store、cleanup 是独立 SQLite 测试存储与清理函数。
	store, cleanup := newAdapterTestStore(t)
	defer cleanup()
	// ctx 是本次本地检索使用的上下文。
	ctx := context.Background()
	// owner、ownerErr 是夹具账号 cid 的所属用户。
	owner, ownerErr := store.Users.GetByUsername(ctx, "admin")
	if ownerErr != nil {
		t.Fatal(ownerErr)
	}
	// session 是非敏感本地会话数据。
	session := db.ChatSession{CookieID: "cid", ChatID: "search-chat", BuyerID: "buyer", BuyerName: "Alice", ItemID: "item", ItemTitle: "item-title", LastMessageAt: 100, LastMessage: "hello"}
	// message、inserted、saveErr 是本地消息写入结果。
	message, inserted, saveErr := store.Chats.SaveMessage(ctx, session, db.ChatMessage{MessageKey: "search-message", Direction: "incoming", SenderName: "Alice", MessageType: "system", Content: "hello", SentAt: 100, ReviewActor: "buyer", ReviewStage: "BUYER_RATE_SELLER"}, false)
	if saveErr != nil || !inserted {
		t.Fatalf("save inserted=%v err=%v", inserted, saveErr)
	}
	// noteErr 是本地备注保存结果。
	if _, noteErr := store.Chats.SaveBuyerNote(ctx, db.ChatBuyerNote{CookieID: "cid", BuyerID: "buyer", Content: "备注"}); noteErr != nil {
		t.Fatal(noteErr)
	}
	// repository 是注入本地数据库的生产适配器。
	repository := NewChatRepository(store)
	// service 是只构造本地能力的应用服务，无法发起平台补全。
	service := chatapp.New(repository)
	// result、searchErr 是全量搜索的应用结果。
	result, searchErr := service.SearchChat(ctx, chatapp.SearchQuery{UserID: owner.ID, Query: "hello"})
	if searchErr != nil || len(result.Sessions) != 1 || len(result.Messages) != 1 || result.Sessions[0].Session.BuyerNote != "备注" || result.Messages[0].Session.LastMessage != "hello" || result.Messages[0].Message.ReviewActor != "buyer" {
		t.Fatalf("result=%+v err=%v", result, searchErr)
	}
	// messages、messageErr 是会内搜索的应用结果。
	messages, messageErr := service.SearchConversationMessages(ctx, owner.ID, "cid", "search-chat", "alice", 30)
	if messageErr != nil || len(messages) != 1 || messages[0].ID != message.ID || messages[0].ReviewStage != "BUYER_RATE_SELLER" {
		t.Fatalf("messages=%+v err=%v", messages, messageErr)
	}
	// window、windowErr 是锚点上下文的应用结果。
	window, windowErr := service.ListStoredMessagesAround(ctx, owner.ID, "cid", "search-chat", message.ID, 40)
	if windowErr != nil || len(window.Messages) != 1 || window.Session.BuyerNote != "备注" || window.HasMoreBefore || window.HasMoreAfter {
		t.Fatalf("window=%+v err=%v", window, windowErr)
	}
	// missingErr 是不存在锚点的稳定应用错误。
	if _, missingErr := service.ListStoredMessagesAround(ctx, owner.ID, "cid", "search-chat", message.ID+10, 40); !errors.Is(missingErr, chatapp.ErrChatSessionNotFound) {
		t.Fatalf("missing err=%v", missingErr)
	}
	// sessions、listErr 是旧会话列表中的本地备注。
	sessions, listErr := repository.ListSessions(ctx, owner.ID, "cid", 30)
	if listErr != nil || len(sessions) != 1 || sessions[0].BuyerNote != "备注" {
		t.Fatalf("sessions=%+v err=%v", sessions, listErr)
	}
	// page、pageErr 是键集分页中的本地备注。
	page, pageErr := repository.ListSessionPage(ctx, owner.ID, "cid", nil, 30)
	if pageErr != nil || len(page.Sessions) != 1 || page.Sessions[0].BuyerNote != "备注" {
		t.Fatalf("page=%+v err=%v", page, pageErr)
	}
	// lookup、supported 是精确会话查询端口及装配状态。
	lookup, supported := repository.(chatapp.SessionLookupRepository)
	if !supported {
		t.Fatal("缺少精确查询端口")
	}
	// found、findErr 是精确查询中的本地备注。
	found, findErr := lookup.FindSession(ctx, owner.ID, "cid", "search-chat")
	if findErr != nil || found.BuyerNote != "备注" {
		t.Fatalf("found=%+v err=%v", found, findErr)
	}
	// closeErr 模拟本地数据库故障，所有搜索必须返回错误而不是尝试平台补全。
	if closeErr := store.DB.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	// searchErr 是全库搜索数据库关闭错误。
	if _, searchErr := service.SearchChat(ctx, chatapp.SearchQuery{UserID: owner.ID, Query: "hello"}); searchErr == nil {
		t.Fatal("数据库关闭错误被吞掉")
	}
	// messageErr 是会内搜索数据库关闭错误。
	if _, messageErr := service.SearchConversationMessages(ctx, owner.ID, "cid", "search-chat", "hello", 30); messageErr == nil {
		t.Fatal("数据库关闭错误被吞掉")
	}
	// windowErr 是锚点读取数据库关闭错误。
	if _, windowErr := service.ListStoredMessagesAround(ctx, owner.ID, "cid", "search-chat", message.ID, 30); windowErr == nil {
		t.Fatal("数据库关闭错误被吞掉")
	}
}

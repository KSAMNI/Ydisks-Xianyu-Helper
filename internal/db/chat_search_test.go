package db

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
)

// chatSearchFixture 为 t 创建两个归属用户、三个账号和同名会话，返回存储与搜索用户；清理由测试自动执行。
func chatSearchFixture(t *testing.T) (*Store, int64) {
	t.Helper()
	// store、cleanup 是独立 SQLite 数据库及释放函数。
	store, cleanup := newTestDB(t)
	t.Cleanup(cleanup)
	// owner 是搜索用户标识；其他用户仅用于验证隔离。
	var owner int64
	// userIndex 是当前创建的用户编号。
	for userIndex := 0; userIndex < 2; userIndex++ {
		// userID 是当前测试用户主键。
		var userID int64
		// createErr 是用户夹具创建错误。
		if createErr := store.DB.QueryRow(`INSERT INTO users(username,email,password_hash) VALUES(?,?,?) RETURNING id`, fmt.Sprintf("search%d", userIndex), fmt.Sprintf("search%d@test.invalid", userIndex), "hash").Scan(&userID); createErr != nil {
			t.Fatal(createErr)
		}
		if userIndex == 0 {
			owner = userID
		}
		// accounts 是当前用户拥有的账号集合。
		accounts := []string{"foreign"}
		if userIndex == 0 {
			accounts = []string{"a", "b"}
		}
		// account 是当前需要创建的账号标识。
		for _, account := range accounts {
			// createErr 是账号归属夹具写入失败原因。
			if createErr := store.Cookies.CreateOwned(context.Background(), account, "fixture", userID); createErr != nil {
				t.Fatal(createErr)
			}
			// session 是带多个可搜索字段的会话摘要。
			session := ChatSession{CookieID: account, ChatID: "chat", BuyerID: "buyer", BuyerName: "Alice", ItemID: "product", ItemTitle: "Widget", LastMessage: "Latest", LastMessageAt: 500, ItemImageURL: "https://test.invalid/item"}
			// saveErr 是会话夹具落库失败原因。
			if saveErr := store.Chats.UpsertSession(context.Background(), session); saveErr != nil {
				t.Fatal(saveErr)
			}
			// messageIndex 是当前消息编号；前三条相同时间用于验证主键排序。
			for messageIndex := 0; messageIndex < 5; messageIndex++ {
				// message 是包含字面量通配符的本地消息。
				message := ChatMessage{MessageKey: fmt.Sprintf("%s-%d", account, messageIndex), Direction: "incoming", SenderID: "buyer", SenderName: "Alice", MessageType: "text", Content: "Need 100%_! Match", SentAt: 100 + int64(messageIndex/3)}
				// saveErr 是消息夹具落库失败原因。
				if _, _, saveErr := store.Chats.SaveMessage(context.Background(), session, message, false); saveErr != nil {
					t.Fatal(saveErr)
				}
			}
			// noteErr 是该账号买家备注创建结果。
			if _, noteErr := store.Chats.SaveBuyerNote(context.Background(), ChatBuyerNote{CookieID: account, BuyerID: "buyer", Content: "Frequent"}); noteErr != nil {
				t.Fatal(noteErr)
			}
		}
	}
	return store, owner
}

// TestSearchChatIsolationAndFields 验证全库检索按用户隔离、各字段命中、字面量转义和备注投影。
func TestSearchChatIsolationAndFields(t *testing.T) {
	// store、owner 是本地聊天夹具及查询用户。
	store, owner := chatSearchFixture(t)
	// ctx 是本地查询上下文。
	ctx := context.Background()
	// keyword 是当前待验证的会话字段关键词。
	for _, keyword := range []string{"alice", "buyer", "widget", "product", "latest", "frequent"} {
		// result、searchErr 是全账号会话检索结果及错误。
		result, searchErr := store.Chats.SearchChat(ctx, ChatSearchQuery{UserID: owner, Query: keyword, Scope: "sessions"})
		if searchErr != nil || len(result.Sessions) != 2 || len(result.Messages) != 0 {
			t.Fatalf("keyword=%s sessions=%d err=%v", keyword, len(result.Sessions), searchErr)
		}
		// hit 是当前用户范围内的会话命中。
		for _, hit := range result.Sessions {
			if hit.Session.CookieID == "foreign" || hit.Session.BuyerNote != "Frequent" || len(hit.MatchedFields) == 0 {
				t.Fatalf("invalid session hit: %+v", hit)
			}
		}
	}
	// result、searchErr 是字面量通配符消息检索结果及错误。
	result, searchErr := store.Chats.SearchChat(ctx, ChatSearchQuery{UserID: owner, CookieID: "a", Query: "100%_!", Scope: "messages", Limit: 2})
	if searchErr != nil || len(result.Messages) != 2 || result.Messages[0].Message.ID <= result.Messages[1].Message.ID || result.Messages[0].Session.ItemImageURL == "" || result.Messages[0].Session.LastMessageAt != 500 {
		t.Fatalf("result=%+v err=%v", result, searchErr)
	}
	// isolated、isolatedErr 是越权账号查询结果，必须无命中且不读取凭证。
	isolated, isolatedErr := store.Chats.SearchChat(ctx, ChatSearchQuery{UserID: owner, CookieID: "foreign", Query: "alice"})
	if isolatedErr != nil || len(isolated.Sessions)+len(isolated.Messages) != 0 {
		t.Fatalf("foreign query err=%v", isolatedErr)
	}
	// wildcard、wildcardErr 是含未存在字面量字符的查询，不能当通配符匹配。
	wildcard, wildcardErr := store.Chats.SearchChat(ctx, ChatSearchQuery{UserID: owner, Query: "100%X", Scope: "messages"})
	if wildcardErr != nil || len(wildcard.Messages) != 0 {
		t.Fatalf("wildcard result=%+v err=%v", wildcard, wildcardErr)
	}
	// orderErr 是无商品缓存订单夹具写入结果，检索不能要求商品存在。
	if _, orderErr := store.DB.ExecContext(ctx, `INSERT INTO orders(order_id,cookie_id,buyer_id,item_id,receiver_name) VALUES(?,?,?,?,?)`, "order-unique", "a", "buyer", "missing-product", "ReceiverUnique"); orderErr != nil {
		t.Fatal(orderErr)
	}
	// keyword 是订单编号及收件人两个检索入口。
	for _, keyword := range []string{"order-unique", "receiverunique"} {
		// orderHit、orderErr 是订单关联搜索结果。
		orderHit, orderErr := store.Chats.SearchChat(ctx, ChatSearchQuery{UserID: owner, Query: keyword, Scope: "sessions"})
		if orderErr != nil || len(orderHit.Sessions) != 1 || !reflect.DeepEqual(orderHit.Sessions[0].MatchedFields, []string{"order"}) {
			t.Fatalf("order hit=%+v err=%v", orderHit, orderErr)
		}
	}
	// updateErr 是隐藏会话操作结果。
	if _, updateErr := store.DB.ExecContext(ctx, `UPDATE chat_sessions SET user_hidden_at=1 WHERE cookie_id='a'`); updateErr != nil {
		t.Fatal(updateErr)
	}
	// hidden、hiddenErr 是隐藏会话后的全库搜索结果。
	hidden, hiddenErr := store.Chats.SearchChat(ctx, ChatSearchQuery{UserID: owner, Query: "alice"})
	if hiddenErr != nil || len(hidden.Sessions) != 1 || len(hidden.Messages) != 5 || hidden.Sessions[0].Session.CookieID != "b" {
		t.Fatalf("hidden=%+v err=%v", hidden, hiddenErr)
	}
}

// TestSearchChatConversationWindowAndCutoff 验证会内搜索、水位、锚点时间主键排序与两侧剩余标志。
func TestSearchChatConversationWindowAndCutoff(t *testing.T) {
	// store、owner 是测试数据库和用户归属。
	store, owner := chatSearchFixture(t)
	// ctx 是本地检索上下文。
	ctx := context.Background()
	// messages、searchErr 是单会话正文命中。
	messages, searchErr := store.Chats.SearchConversationMessages(ctx, owner, "a", "chat", "match", 100)
	if searchErr != nil || len(messages) != 5 {
		t.Fatalf("messages=%d err=%v", len(messages), searchErr)
	}
	// anchor 是时间相同的中间消息，用于证明稳定主键边界。
	anchor := messages[2]
	// window、windowErr 是前后一条加锚点的上下文。
	window, windowErr := store.Chats.ListStoredMessagesAround(ctx, owner, "a", "chat", anchor.ID, 3)
	if windowErr != nil || len(window.Messages) != 3 || window.Messages[1].ID != anchor.ID || !window.HasMoreBefore || !window.HasMoreAfter || window.Session.BuyerNote != "Frequent" {
		t.Fatalf("window=%+v err=%v", window, windowErr)
	}
	// index、message 是时间正序校验中的当前消息。
	for index, message := range window.Messages {
		if index > 0 && (window.Messages[index-1].SentAt > message.SentAt || (window.Messages[index-1].SentAt == message.SentAt && window.Messages[index-1].ID >= message.ID)) {
			t.Fatal("上下文排序错误")
		}
	}
	// foreignErr 是跨账号锚点读取错误。
	if _, foreignErr := store.Chats.ListStoredMessagesAround(ctx, owner, "b", "chat", anchor.ID, 3); !errors.Is(foreignErr, ErrNotFound) {
		t.Fatalf("foreign anchor err=%v", foreignErr)
	}
	// updateErr 是模拟平台历史水位和偏移本地时钟的更新结果。
	if _, updateErr := store.DB.ExecContext(ctx, `UPDATE chat_sessions SET messages_cleared_at=100,local_messages_cleared_at=10000 WHERE cookie_id='a'`); updateErr != nil {
		t.Fatal(updateErr)
	}
	// after、afterErr 是截止线后的会内命中，本地时钟不得吞掉合法平台消息。
	after, afterErr := store.Chats.SearchConversationMessages(ctx, owner, "a", "chat", "match", 0)
	if afterErr != nil || len(after) != 2 {
		t.Fatalf("after=%d err=%v", len(after), afterErr)
	}
	// cutoffErr 是已清空锚点定位结果。
	if _, cutoffErr := store.Chats.ListStoredMessagesAround(ctx, owner, "a", "chat", anchor.ID, 3); !errors.Is(cutoffErr, ErrNotFound) {
		t.Fatalf("cutoff anchor err=%v", cutoffErr)
	}
	// single、singleErr 是只有锚点的一条上下文，用于覆盖零侧边配额。
	single, singleErr := store.Chats.ListStoredMessagesAround(ctx, owner, "a", "chat", after[0].ID, 1)
	if singleErr != nil || len(single.Messages) != 1 || !single.HasMoreBefore || single.HasMoreAfter {
		t.Fatalf("single=%+v err=%v", single, singleErr)
	}
	// cancelled、cancel 是用于验证本地数据库取消的已取消上下文。
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	// cancelErr 是已取消请求的数据库检索结果。
	if _, cancelErr := store.Chats.SearchChat(cancelled, ChatSearchQuery{UserID: owner, Query: "match"}); !errors.Is(cancelErr, context.Canceled) {
		t.Fatalf("cancel err=%v", cancelErr)
	}
}

// TestSearchChatValidation 验证搜索缺省、上限及无效条件不访问平台。
func TestSearchChatValidation(t *testing.T) {
	// normalized、normalizeErr 是缺省查询归一化结果。
	normalized, normalizeErr := normalizeChatSearchQuery(ChatSearchQuery{UserID: 1, Query: " test "})
	if normalizeErr != nil || normalized.Query != "test" || normalized.Scope != "all" || normalized.Limit != 30 {
		t.Fatalf("normalized=%+v err=%v", normalized, normalizeErr)
	}
	// normalized、normalizeErr 复用为超上限查询归一化结果。
	normalized, normalizeErr = normalizeChatSearchQuery(ChatSearchQuery{UserID: 1, Query: "test", Limit: 101, Scope: "MESSAGES"})
	if normalizeErr != nil || normalized.Limit != 100 || normalized.Scope != "messages" {
		t.Fatalf("normalized=%+v err=%v", normalized, normalizeErr)
	}
	// invalid 是当前应被拒绝的查询输入。
	for _, invalid := range []ChatSearchQuery{{Query: "x"}, {UserID: 1}, {UserID: 1, Query: "x", Scope: "invalid"}} {
		// validationErr 是当前无效参数的归一化错误。
		if _, validationErr := normalizeChatSearchQuery(invalid); validationErr == nil {
			t.Fatal("无效输入被接受")
		}
	}
	// empty 是尚未装配数据库的聊天仓储。
	var empty *ChatStore
	// unavailableErr 是缺失存储的搜索错误。
	if _, unavailableErr := empty.SearchChat(context.Background(), ChatSearchQuery{}); unavailableErr == nil {
		t.Fatal("缺失存储被接受")
	}
}

package chat

import (
	"context"
	"errors"
	"testing"
)

// localSearchStub 仅承载测试需要的本地搜索结果，不提供平台能力；旧列表端口由嵌入接口满足。
type localSearchStub struct {
	// Repository 满足服务构造需要的列表接口，测试不调用未实现的方法。
	Repository
	// query 保存最后一次全库搜索输入，以验证归一化及账号范围。
	query SearchQuery
	// limit 保存会内搜索或锚点查询的实际上限。
	limit int
	// err 是测试注入的本地读取错误。
	err error
}

// SearchChat 保存 ctx 和 query 对应的本地搜索条件；取消优先于注入错误，返回稳定命中用于映射验证。
func (r *localSearchStub) SearchChat(ctx context.Context, query SearchQuery) (SearchResult, error) {
	r.query = query
	if ctx.Err() != nil {
		return SearchResult{}, ctx.Err()
	}
	return SearchResult{Sessions: []SessionSearchHit{{Session: Session{AccountID: query.CookieID, BuyerNote: "备注"}}}}, r.err
}

// SearchConversationMessages 接收 userID/cookieID/chatID 定位和 query 关键词，以 limit 记录配额；ctx 取消与注入错误直接返回。
func (r *localSearchStub) SearchConversationMessages(ctx context.Context, userID int64, cookieID, chatID, query string, limit int) ([]Message, error) {
	r.limit = limit
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return []Message{{AccountID: cookieID, ChatID: chatID, Content: query}}, r.err
}

// ListStoredMessagesAround 接收 userID/cookieID/chatID 及 anchorMessageID 定位，记录 limit，ctx 取消与注入错误直接返回。
func (r *localSearchStub) ListStoredMessagesAround(ctx context.Context, userID int64, cookieID, chatID string, anchorMessageID int64, limit int) (MessageWindow, error) {
	r.limit = limit
	if ctx.Err() != nil {
		return MessageWindow{}, ctx.Err()
	}
	return MessageWindow{AnchorMessageID: anchorMessageID, Session: Session{AccountID: cookieID, ChatID: chatID}, HasMoreBefore: true}, r.err
}

// TestLocalSearchService 验证本地端口调用、归一化、上限、错误和取消；不会调用服务的任何平台刷新能力。
func TestLocalSearchService(t *testing.T) {
	// repository 是不具备平台能力的本地搜索替身。
	repository := &localSearchStub{}
	// service 是只注入本地仓储的聊天应用服务。
	service := New(repository)
	// ctx 是非取消测试上下文。
	ctx := context.Background()
	// result、searchErr 是全库搜索命中与应用错误。
	result, searchErr := service.SearchChat(ctx, SearchQuery{UserID: 1, CookieID: " a ", Query: " x ", Limit: 200})
	if searchErr != nil || len(result.Sessions) != 1 || repository.query.CookieID != "a" || repository.query.Query != "x" || repository.query.Scope != "all" || repository.query.Limit != 100 {
		t.Fatalf("result=%+v query=%+v err=%v", result, repository.query, searchErr)
	}
	// messages、messageErr 是会内搜索返回值与错误。
	messages, messageErr := service.SearchConversationMessages(ctx, 1, " a ", " c ", " x ", 0)
	if messageErr != nil || len(messages) != 1 || messages[0].Content != "x" || messages[0].ChatID != "c" || repository.limit != 30 {
		t.Fatalf("messages=%+v err=%v", messages, messageErr)
	}
	// window、windowErr 是锚点上下文返回值与错误。
	window, windowErr := service.ListStoredMessagesAround(ctx, 1, " a ", " c ", 10, 500)
	if windowErr != nil || window.AnchorMessageID != 10 || repository.limit != 200 {
		t.Fatalf("window=%+v err=%v", window, windowErr)
	}
	// window、windowErr 复用验证默认锚点上限。
	window, windowErr = service.ListStoredMessagesAround(ctx, 1, "a", "c", 10, 0)
	if windowErr != nil || repository.limit != 40 {
		t.Fatalf("default window=%+v err=%v", window, windowErr)
	}
	if searchLimit(1) != 1 || searchLimit(0) != 30 || searchLimit(200) != 100 {
		t.Fatal("搜索上限错误")
	}
	// failure 是纯本地失败哨兵，不能被吞掉或改成平台重试。
	failure := errors.New("local read failure")
	repository.err = failure
	// searchErr 是注入错误的搜索结果。
	if _, searchErr := service.SearchChat(ctx, SearchQuery{UserID: 1, Query: "x"}); !errors.Is(searchErr, failure) {
		t.Fatalf("search err=%v", searchErr)
	}
	// messageErr 是注入错误的会内搜索结果。
	if _, messageErr := service.SearchConversationMessages(ctx, 1, "a", "c", "x", 1); !errors.Is(messageErr, failure) {
		t.Fatalf("message err=%v", messageErr)
	}
	// windowErr 是注入错误的上下文结果。
	if _, windowErr := service.ListStoredMessagesAround(ctx, 1, "a", "c", 1, 1); !errors.Is(windowErr, failure) {
		t.Fatalf("window err=%v", windowErr)
	}
	// cancelled、cancel 是已取消本地请求上下文及其取消函数。
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	// cancelErr 是端口传播的取消错误。
	if _, cancelErr := service.SearchChat(cancelled, SearchQuery{UserID: 1, Query: "x"}); !errors.Is(cancelErr, context.Canceled) {
		t.Fatalf("cancel err=%v", cancelErr)
	}
}

// TestLocalSearchServiceInvalidAndUnavailable 验证无效参数和未装配搜索能力不会回退平台。
func TestLocalSearchServiceInvalidAndUnavailable(t *testing.T) {
	// ctx 是测试输入校验使用的上下文。
	ctx := context.Background()
	// service 是只有旧列表接口的服务，不支持搜索能力。
	service := New(&struct{ Repository }{})
	// query 是当前无效用户、空关键词或范围条件。
	for _, query := range []SearchQuery{{Query: "x"}, {UserID: 1}, {UserID: 1, Query: "x", Scope: "bad"}} {
		// inputErr 是本轮校验错误。
		if _, inputErr := service.SearchChat(ctx, query); !errors.Is(inputErr, ErrInvalidInput) {
			t.Fatalf("input err=%v", inputErr)
		}
	}
	// unavailableErr 是合法输入但搜索端口缺失的结果。
	if _, unavailableErr := service.SearchChat(ctx, SearchQuery{UserID: 1, Query: "x"}); !errors.Is(unavailableErr, ErrSessionUnavailable) {
		t.Fatalf("unavailable err=%v", unavailableErr)
	}
	// unavailableErr 是合法会内输入但端口缺失的结果。
	if _, unavailableErr := service.SearchConversationMessages(ctx, 1, "a", "c", "x", 1); !errors.Is(unavailableErr, ErrSessionUnavailable) {
		t.Fatalf("unavailable err=%v", unavailableErr)
	}
	// unavailableErr 是合法锚点输入但端口缺失的结果。
	if _, unavailableErr := service.ListStoredMessagesAround(ctx, 1, "a", "c", 1, 1); !errors.Is(unavailableErr, ErrSessionUnavailable) {
		t.Fatalf("unavailable err=%v", unavailableErr)
	}
	// inputErr 是缺少会话标识的输入错误。
	if _, inputErr := service.SearchConversationMessages(ctx, 1, "a", "", "x", 1); !errors.Is(inputErr, ErrInvalidInput) {
		t.Fatalf("input err=%v", inputErr)
	}
	// inputErr 是无效锚点的输入错误。
	if _, inputErr := service.ListStoredMessagesAround(ctx, 1, "a", "c", 0, 1); !errors.Is(inputErr, ErrInvalidInput) {
		t.Fatalf("input err=%v", inputErr)
	}
	// empty 是没有构造的服务，必须安全拒绝请求。
	var empty *Service
	// inputErr 是未构造服务的全库输入错误。
	if _, inputErr := empty.SearchChat(ctx, SearchQuery{UserID: 1, Query: "x"}); !errors.Is(inputErr, ErrInvalidInput) {
		t.Fatalf("input err=%v", inputErr)
	}
}

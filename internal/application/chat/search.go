package chat

import (
	"context"
	"strings"
)

// SearchQuery 是本地聊天检索条件；UserID 隔离用户，CookieID 可选限定账号，Query 去空白后必须非空。
type SearchQuery struct {
	// UserID 是当前已认证用户的本地主键，不读取账号凭证。
	UserID int64
	// CookieID 是可选账号标识，空串搜索该用户的所有账号。
	CookieID string
	// Query 是字面量子串关键词，不解释为通配符或正则表达式。
	Query string
	// Scope 可取 all、sessions、messages；空串默认 all。
	Scope string
	// Limit 是每类命中的上限，默认 30，最大 100。
	Limit int
}

// SessionSearchHit 保存命中的会话与有序字段标签。
type SessionSearchHit struct {
	// Session 是含本地买家备注的会话摘要。
	Session Session
	// MatchedFields 标识昵称、备注、商品、最近消息或订单等匹配来源。
	MatchedFields []string
}

// MessageSearchHit 保存正文或发送者名称命中的消息及会话摘要。
type MessageSearchHit struct {
	// Message 是本地已存消息，不含平台凭证。
	Message Message
	// Session 是消息所属账号与会话的展示摘要。
	Session Session
}

// SearchResult 同时承载会话及消息命中，未搜索的类别保持空集合。
type SearchResult struct {
	// Sessions 按最近消息时间及会话标识倒序排列。
	Sessions []SessionSearchHit
	// Messages 按发送时间及本地主键倒序排列。
	Messages []MessageSearchHit
}

// MessageWindow 是点击搜索命中后定位锚点的本地上下文。
type MessageWindow struct {
	// Messages 按时间、主键升序返回，始终包含可见锚点。
	Messages []Message
	// HasMoreBefore 表示切片前仍存在本地可见消息。
	HasMoreBefore bool
	// HasMoreAfter 表示切片后仍存在本地可见消息。
	HasMoreAfter bool
	// Session 是锚点所属会话的完整非敏感摘要。
	Session Session
	// AnchorMessageID 是本次定位的本地主键。
	AnchorMessageID int64
}

// SearchRepository 是搜索用例消费的只读本地端口，不提供平台刷新能力。
type SearchRepository interface {
	// SearchChat 按 query 的用户、可选账号、关键词和范围检索本地会话及消息，错误原样返回。
	SearchChat(ctx context.Context, query SearchQuery) (SearchResult, error)
	// SearchConversationMessages 按 userID、cookieID、chatID 限定会话，query 字面量匹配正文或发送者，limit 限制倒序结果。
	SearchConversationMessages(ctx context.Context, userID int64, cookieID, chatID, query string, limit int) ([]Message, error)
	// ListStoredMessagesAround 按 userID、cookieID、chatID 校验锚点归属，anchorMessageID 定位消息，limit 限制正序切片总量。
	ListStoredMessagesAround(ctx context.Context, userID int64, cookieID, chatID string, anchorMessageID int64, limit int) (MessageWindow, error)
}

// SearchChat 对 query 做输入校验与缺省归一化后执行纯本地检索；ctx 取消传递给仓储，不调用身份或平台刷新端口。
func (s *Service) SearchChat(ctx context.Context, query SearchQuery) (SearchResult, error) {
	query.CookieID = strings.TrimSpace(query.CookieID)
	query.Query = strings.TrimSpace(query.Query)
	query.Scope = strings.ToLower(strings.TrimSpace(query.Scope))
	if s == nil || s.repository == nil || query.UserID <= 0 || query.Query == "" {
		return SearchResult{}, ErrInvalidInput
	}
	if query.Scope == "" {
		query.Scope = "all"
	}
	if query.Scope != "all" && query.Scope != "sessions" && query.Scope != "messages" {
		return SearchResult{}, ErrInvalidInput
	}
	query.Limit = searchLimit(query.Limit)
	// repository、supported 是仓储只读搜索能力与装配状态；缺失时返回稳定错误，不回退平台请求。
	repository, supported := s.repository.(SearchRepository)
	if !supported {
		return SearchResult{}, ErrSessionUnavailable
	}
	return repository.SearchChat(ctx, query)
}

// searchLimit 将 limit 归一为默认 30、上限 100 的搜索条数，不改变正值下限。
func searchLimit(limit int) int {
	if limit <= 0 {
		return 30
	}
	if limit > 100 {
		return 100
	}
	return limit
}

// SearchConversationMessages 在 userID 拥有的 cookieID/chatID 会话内按 query 搜索；limit 控制命中数，ctx 取消及仓储错误原样传播。
func (s *Service) SearchConversationMessages(ctx context.Context, userID int64, cookieID, chatID, query string, limit int) ([]Message, error) {
	cookieID, chatID, query = strings.TrimSpace(cookieID), strings.TrimSpace(chatID), strings.TrimSpace(query)
	if s == nil || s.repository == nil || userID <= 0 || cookieID == "" || chatID == "" || query == "" {
		return nil, ErrInvalidInput
	}
	// repository、supported 保存纯本地会内搜索端口和装配状态。
	repository, supported := s.repository.(SearchRepository)
	if !supported {
		return nil, ErrSessionUnavailable
	}
	return repository.SearchConversationMessages(ctx, userID, cookieID, chatID, query, searchLimit(limit))
}

// ListStoredMessagesAround 在 userID 的 cookieID/chatID 会话内读取 anchorMessageID 的上下文，limit 默认 40、最大 200；不存在或越权锚点返回仓储映射的未找到错误。
func (s *Service) ListStoredMessagesAround(ctx context.Context, userID int64, cookieID, chatID string, anchorMessageID int64, limit int) (MessageWindow, error) {
	cookieID, chatID = strings.TrimSpace(cookieID), strings.TrimSpace(chatID)
	if s == nil || s.repository == nil || userID <= 0 || cookieID == "" || chatID == "" || anchorMessageID <= 0 {
		return MessageWindow{}, ErrInvalidInput
	}
	if limit <= 0 {
		limit = 40
	}
	if limit > 200 {
		limit = 200
	}
	// repository、supported 保存纯本地消息定位端口及装配状态。
	repository, supported := s.repository.(SearchRepository)
	if !supported {
		return MessageWindow{}, ErrSessionUnavailable
	}
	return repository.ListStoredMessagesAround(ctx, userID, cookieID, chatID, anchorMessageID, limit)
}

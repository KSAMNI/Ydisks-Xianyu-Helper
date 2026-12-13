package db

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// 聊天全量搜索与锚点切片使用的范围取值、上限和错误。
const (
	// ChatSearchScopeAll 表示同时搜索会话摘要与消息正文。
	ChatSearchScopeAll = "all"
	// ChatSearchScopeSessions 表示只搜索会话摘要字段。
	ChatSearchScopeSessions = "sessions"
	// ChatSearchScopeMessages 表示只搜索消息正文与发送者名称。
	ChatSearchScopeMessages = "messages"
	// chatSearchDefaultLimit 是未指定或非法上限时使用的默认结果条数。
	chatSearchDefaultLimit = 30
	// chatSearchMaxLimit 是单次搜索允许返回的最大条数，防止一次请求拉取过多本地历史。
	chatSearchMaxLimit = 100
	// chatWindowDefaultLimit 是锚点上下文切片未指定上限时使用的默认总条数。
	chatWindowDefaultLimit = 40
	// chatWindowMaxLimit 是锚点上下文切片允许返回的最大总条数。
	chatWindowMaxLimit = 200
)

// ErrChatSearchQueryEmpty 表示聊天搜索关键词或归属用户去除首尾空白后为空。
var ErrChatSearchQueryEmpty = errors.New("聊天搜索关键词为空")

// ErrChatSearchScopeInvalid 表示聊天搜索范围不是 all、sessions 或 messages。
var ErrChatSearchScopeInvalid = errors.New("聊天搜索范围无效")

// ErrChatConversationRequired 表示会话内搜索或锚点切片缺少账号、会话或锚点标识。
var ErrChatConversationRequired = errors.New("聊天会话定位不完整")

// ChatSearchQuery 是全量本地聊天搜索的非敏感查询条件。
type ChatSearchQuery struct {
	// UserID 是发起搜索的用户标识，所有命中都必须归属该用户。
	UserID int64
	// CookieID 是可选账号过滤；为空时搜索该用户拥有的全部账号。
	CookieID string
	// Query 是用户输入的关键词，调用方必须保证去除首尾空白后非空。
	Query string
	// Scope 是搜索范围：all、sessions 或 messages，空值按 all 处理。
	Scope string
	// Limit 是会话命中与消息命中各自的返回上限，默认 30 且不超过 100。
	Limit int
}

// ChatSessionSearchHit 是会话维度的搜索命中，MatchedFields 说明命中字段。
type ChatSessionSearchHit struct {
	// Session 是带买家备注的会话摘要。
	Session ChatSession
	// MatchedFields 是命中字段名集合，例如 buyer_name、buyer_note、order。
	MatchedFields []string
}

// ChatMessageSearchHit 是消息维度的搜索命中，附带所属会话摘要。
type ChatMessageSearchHit struct {
	// Message 是命中的聊天消息正文。
	Message ChatMessage
	// Session 是消息所属会话的摘要与买家备注。
	Session ChatSession
}

// ChatSearchResult 是全量聊天搜索返回的会话命中与消息命中集合。
type ChatSearchResult struct {
	// Sessions 是按最近消息时间倒序排列的会话命中。
	Sessions []ChatSessionSearchHit
	// Messages 是按消息时间倒序排列的消息命中。
	Messages []ChatMessageSearchHit
}

// ChatMessageWindow 是以锚点消息为中心的消息上下文切片结果。
type ChatMessageWindow struct {
	// Messages 是按时间正序排列的上下文消息，包含锚点本身。
	Messages []ChatMessage
	// HasMoreBefore 表示锚点之前还存在未返回的更早消息。
	HasMoreBefore bool
	// HasMoreAfter 表示锚点之后还存在未返回的更新消息。
	HasMoreAfter bool
	// Session 是锚点消息所属会话摘要；会话不可见时保持零值。
	Session ChatSession
	// AnchorMessageID 是本次切片定位的锚点消息本地主键。
	AnchorMessageID int64
}

// chatMessageSelectColumns 是消息查询共用的非敏感列清单，与 ChatMessage 扫描顺序一致。
const chatMessageSelectColumns = `m.id,m.cookie_id,m.chat_id,m.message_key,m.direction,m.sender_id,m.sender_name,
	m.message_type,m.content,m.media_duration,m.status,m.read_status,m.read_at,m.sent_at,m.review_actor,m.review_stage`

// chatVisibleMessageFilter 是消息查询共用的可见会话与本地清空截止线过滤片段。
// 清空事务物理删除旧消息；持久化平台水位过滤历史回灌，不能把本机观察时钟与平台 sent_at 比较。
const chatVisibleMessageFilter = `cs.is_visible=? AND cs.user_hidden_at=0
	AND (cs.messages_cleared_at=0 OR m.sent_at>cs.messages_cleared_at)`

// chatSearchSessionFlags 把派生查询的命中标记列映射到对外字段名，顺序与投影列一致。
var chatSearchSessionFlags = [][2]string{
	{"m_buyer_name", "buyer_name"},
	{"m_buyer_id", "buyer_id"},
	{"m_item_title", "item_title"},
	{"m_item_id", "item_id"},
	{"m_last_message", "last_message"},
	{"m_buyer_note", "buyer_note"},
	{"m_order", "order"},
}

// chatSessionScanTargets 返回通用会话列对应的扫描目标，顺序与 chatSessionSelectColumns 严格一致。
func chatSessionScanTargets(session *ChatSession) []any {
	return []any{&session.CookieID, &session.ChatID, &session.BuyerID, &session.BuyerName, &session.BuyerAvatar,
		&session.ItemID, &session.ItemTitle, &session.ItemImageURL, &session.LastMessage, &session.LastMessageAt, &session.UnreadCount,
		&session.AccountRole, &session.BuyerUserID, &session.SellerUserID, &session.RoleItemID, &session.RoleSource, &session.BuyerNote}
}

// scanChatMessage 把消息列映射到消息模型，不读取任何凭证或平台秘密。
func scanChatMessage(scanner rowScanner, message *ChatMessage) error {
	return scanner.Scan(&message.ID, &message.CookieID, &message.ChatID, &message.MessageKey, &message.Direction,
		&message.SenderID, &message.SenderName, &message.MessageType, &message.Content, &message.MediaDuration,
		&message.Status, &message.ReadStatus, &message.ReadAt, &message.SentAt, &message.ReviewActor, &message.ReviewStage)
}

// normalizeChatSearchQuery 归一化搜索条件：去除空白、缺省范围补 all、限制返回上限。
func normalizeChatSearchQuery(query ChatSearchQuery) (ChatSearchQuery, error) {
	// normalized 保存去除首尾空白后可直接执行的查询条件。
	normalized := ChatSearchQuery{
		UserID:   query.UserID,
		CookieID: strings.TrimSpace(query.CookieID),
		Query:    strings.TrimSpace(query.Query),
		Scope:    strings.ToLower(strings.TrimSpace(query.Scope)),
		Limit:    query.Limit,
	}
	if normalized.UserID <= 0 || normalized.Query == "" {
		return ChatSearchQuery{}, ErrChatSearchQueryEmpty
	}
	switch normalized.Scope {
	case "", ChatSearchScopeAll:
		normalized.Scope = ChatSearchScopeAll
	case ChatSearchScopeSessions, ChatSearchScopeMessages:
	default:
		return ChatSearchQuery{}, ErrChatSearchScopeInvalid
	}
	if normalized.Limit <= 0 {
		normalized.Limit = chatSearchDefaultLimit
	}
	if normalized.Limit > chatSearchMaxLimit {
		normalized.Limit = chatSearchMaxLimit
	}
	return normalized, nil
}

// escapeChatSearchPattern 把关键词转换为大小写不敏感 LIKE 子串匹配的安全模式。
// 转义字符选 ! 而非反斜杠，避免 MySQL 字符串字面量与 PostgreSQL 对反斜杠的解释差异。
func escapeChatSearchPattern(query string) string {
	// escaped 保存把 LIKE 通配符和转义字符自身加倍转义后的关键词。
	escaped := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(strings.TrimSpace(query))
	return "%" + strings.ToLower(escaped) + "%"
}

// SearchChat 执行只读的全量本地聊天搜索：只访问本地数据库，不产生任何平台或 MTOP 请求。
func (s *ChatStore) SearchChat(ctx context.Context, query ChatSearchQuery) (ChatSearchResult, error) {
	if s == nil || s.DB == nil {
		return ChatSearchResult{}, errors.New("聊天存储未初始化")
	}
	// normalized、normalizeErr 保存归一后的查询条件及条件校验错误。
	normalized, normalizeErr := normalizeChatSearchQuery(query)
	if normalizeErr != nil {
		return ChatSearchResult{}, normalizeErr
	}
	// result 保存本次搜索的会话命中与消息命中集合。
	result := ChatSearchResult{}
	if normalized.Scope == ChatSearchScopeAll || normalized.Scope == ChatSearchScopeSessions {
		// sessions、sessionErr 保存会话维度命中及查询错误。
		sessions, sessionErr := s.searchChatSessions(ctx, normalized)
		if sessionErr != nil {
			return ChatSearchResult{}, sessionErr
		}
		result.Sessions = sessions
	}
	if normalized.Scope == ChatSearchScopeAll || normalized.Scope == ChatSearchScopeMessages {
		// messages、messageErr 保存消息维度命中及查询错误。
		messages, messageErr := s.searchChatMessages(ctx, normalized)
		if messageErr != nil {
			return ChatSearchResult{}, messageErr
		}
		result.Messages = messages
	}
	return result, nil
}

// searchChatSessions 在用户拥有的可见会话中搜索昵称、备注、商品、摘要与关联订单。
func (s *ChatStore) searchChatSessions(ctx context.Context, query ChatSearchQuery) ([]ChatSessionSearchHit, error) {
	// pattern 是大小写不敏感 LIKE 子串匹配使用的安全模式。
	pattern := escapeChatSearchPattern(query.Query)
	// innerQuery 投影基础会话列与七个命中标记；外层只按标记过滤，避免重复绑定同一模式参数。
	innerQuery := `SELECT ` + chatSessionSelectColumns + `,
		CASE WHEN LOWER(COALESCE(cs.buyer_name,'')) LIKE ? ESCAPE '!' THEN 1 ELSE 0 END AS m_buyer_name,
		CASE WHEN LOWER(COALESCE(cs.buyer_id,'')) LIKE ? ESCAPE '!' THEN 1 ELSE 0 END AS m_buyer_id,
		CASE WHEN LOWER(COALESCE(cs.item_title,'')) LIKE ? ESCAPE '!' THEN 1 ELSE 0 END AS m_item_title,
		CASE WHEN LOWER(COALESCE(cs.item_id,'')) LIKE ? ESCAPE '!' THEN 1 ELSE 0 END AS m_item_id,
		CASE WHEN LOWER(COALESCE(cs.last_message,'')) LIKE ? ESCAPE '!' THEN 1 ELSE 0 END AS m_last_message,
		CASE WHEN LOWER(COALESCE(n.content,'')) LIKE ? ESCAPE '!' THEN 1 ELSE 0 END AS m_buyer_note,
		CASE WHEN EXISTS (SELECT 1 FROM orders o LEFT JOIN item_info oi ON oi.cookie_id=o.cookie_id AND oi.item_id=o.item_id
			WHERE o.cookie_id=cs.cookie_id AND o.buyer_id=cs.buyer_id AND cs.buyer_id<>'' AND o.deleted_at IS NULL
				AND (LOWER(COALESCE(o.order_id,'')) LIKE ? ESCAPE '!'
					OR LOWER(COALESCE(o.receiver_name,'')) LIKE ? ESCAPE '!'
					OR LOWER(COALESCE(oi.item_title,'')) LIKE ? ESCAPE '!')) THEN 1 ELSE 0 END AS m_order
		FROM chat_sessions cs JOIN cookies c ON c.id=cs.cookie_id ` + chatSessionBuyerNoteJoin + `
		WHERE c.user_id=?`
	// args 按 SQL 占位符顺序收集会话搜索参数；账号过滤按需拼接，避免 PostgreSQL 预编译时 (?='') 触发参数类型无法推断。
	args := []any{pattern, pattern, pattern, pattern, pattern, pattern, pattern, pattern, pattern, query.UserID}
	if query.CookieID != "" {
		innerQuery += ` AND cs.cookie_id=?`
		args = append(args, query.CookieID)
	}
	innerQuery += ` AND cs.is_visible=? AND cs.user_hidden_at=0`
	args = append(args, true, query.Limit)
	// queryText 在外层按命中标记过滤，并保持最近消息优先的稳定排序。
	queryText := `SELECT * FROM (` + innerQuery + `) hit
		WHERE hit.m_buyer_name+hit.m_buyer_id+hit.m_item_title+hit.m_item_id+hit.m_last_message+hit.m_buyer_note+hit.m_order>0
		ORDER BY hit.last_message_at DESC,hit.chat_id DESC LIMIT ?`
	// rows、queryErr 保存会话命中游标及查询失败原因。
	rows, queryErr := s.DB.QueryContext(ctx, queryText, args...)
	if queryErr != nil {
		return nil, queryErr
	}
	defer rows.Close()
	// hits 保存按最近消息时间倒序排列的会话命中。
	hits := make([]ChatSessionSearchHit, 0, query.Limit)
	for rows.Next() {
		// hit 保存当前行映射得到的会话摘要与命中标记。
		var hit ChatSessionSearchHit
		// matched 保存七个命中标记：昵称、对端标识、商品标题、商品标识、摘要、备注、订单。
		var matched [7]int
		// targets 是基础会话列与命中标记组成的扫描目标，顺序与投影列一致。
		targets := append(chatSessionScanTargets(&hit.Session), &matched[0], &matched[1], &matched[2], &matched[3], &matched[4], &matched[5], &matched[6])
		// scanErr 保存当前会话命中行映射失败原因。
		if scanErr := rows.Scan(targets...); scanErr != nil {
			return nil, scanErr
		}
		// index、flag 分别是命中标记下标及其是否命中的取值。
		for index, flag := range matched {
			if flag != 0 {
				hit.MatchedFields = append(hit.MatchedFields, chatSearchSessionFlags[index][1])
			}
		}
		hits = append(hits, hit)
	}
	return hits, rows.Err()
}

// searchChatMessages 在用户拥有的可见会话中搜索消息正文与发送者名称。
func (s *ChatStore) searchChatMessages(ctx context.Context, query ChatSearchQuery) ([]ChatMessageSearchHit, error) {
	// pattern 是大小写不敏感 LIKE 子串匹配使用的安全模式。
	pattern := escapeChatSearchPattern(query.Query)
	// queryText 保存消息正文搜索语句，同时返回所属会话摘要与买家备注。
	queryText := `SELECT ` + chatMessageSelectColumns + `,` + chatSessionSelectColumns + `
		FROM chat_messages m
		JOIN chat_sessions cs ON cs.cookie_id=m.cookie_id AND cs.chat_id=m.chat_id
		JOIN cookies c ON c.id=m.cookie_id ` + chatSessionBuyerNoteJoin + `
		WHERE c.user_id=?`
	// args 按 SQL 占位符顺序收集消息搜索参数；账号过滤按需拼接，兼顾索引命中与 PostgreSQL 严格参数类型检查。
	args := []any{query.UserID}
	if query.CookieID != "" {
		queryText += ` AND m.cookie_id=?`
		args = append(args, query.CookieID)
	}
	queryText += ` AND ` + chatVisibleMessageFilter + `
			AND (LOWER(COALESCE(m.content,'')) LIKE ? ESCAPE '!' OR LOWER(COALESCE(m.sender_name,'')) LIKE ? ESCAPE '!')
		ORDER BY m.sent_at DESC,m.id DESC LIMIT ?`
	args = append(args, true, pattern, pattern, query.Limit)
	// rows、queryErr 保存消息命中游标及查询失败原因。
	rows, queryErr := s.DB.QueryContext(ctx, queryText, args...)
	if queryErr != nil {
		return nil, queryErr
	}
	defer rows.Close()
	// hits 保存按消息时间倒序排列的消息命中。
	hits := make([]ChatMessageSearchHit, 0, query.Limit)
	for rows.Next() {
		// hit 保存当前行映射得到的消息正文与所属会话摘要。
		var hit ChatMessageSearchHit
		// targets 按消息列再会话列组成扫描地址，保留完整摘要及本地备注。
		targets := []any{&hit.Message.ID, &hit.Message.CookieID, &hit.Message.ChatID, &hit.Message.MessageKey,
			&hit.Message.Direction, &hit.Message.SenderID, &hit.Message.SenderName, &hit.Message.MessageType,
			&hit.Message.Content, &hit.Message.MediaDuration, &hit.Message.Status, &hit.Message.ReadStatus,
			&hit.Message.ReadAt, &hit.Message.SentAt, &hit.Message.ReviewActor, &hit.Message.ReviewStage}
		// scanErr 保存完整消息命中行映射失败原因。
		scanErr := rows.Scan(append(targets, chatSessionScanTargets(&hit.Session)...)...)
		if scanErr != nil {
			return nil, scanErr
		}
		hit.Session.CookieID, hit.Session.ChatID = hit.Message.CookieID, hit.Message.ChatID
		hits = append(hits, hit)
	}
	return hits, rows.Err()
}

// SearchConversationMessages 在单个会话内搜索消息正文与发送者名称，供聊天窗口的会内搜索使用。
// 结果按消息时间倒序返回，并同样尊重本地清空截止线与账号归属隔离。
func (s *ChatStore) SearchConversationMessages(ctx context.Context, userID int64, cookieID, chatID, query string, limit int) ([]ChatMessage, error) {
	if s == nil || s.DB == nil {
		return nil, errors.New("聊天存储未初始化")
	}
	// accountID、chatKey 是去除首尾空白后的账号与会话定位键。
	accountID, chatKey := strings.TrimSpace(cookieID), strings.TrimSpace(chatID)
	// keyword 是去除首尾空白后的搜索关键词。
	keyword := strings.TrimSpace(query)
	if userID <= 0 || accountID == "" || chatKey == "" || keyword == "" {
		return nil, ErrChatConversationRequired
	}
	if limit <= 0 {
		limit = chatSearchDefaultLimit
	}
	if limit > chatSearchMaxLimit {
		limit = chatSearchMaxLimit
	}
	// pattern 是大小写不敏感 LIKE 子串匹配使用的安全模式。
	pattern := escapeChatSearchPattern(keyword)
	// queryText 保存单会话消息检索语句，只返回非敏感消息字段。
	queryText := `SELECT ` + chatMessageSelectColumns + `
		FROM chat_messages m
		JOIN chat_sessions cs ON cs.cookie_id=m.cookie_id AND cs.chat_id=m.chat_id
		JOIN cookies c ON c.id=m.cookie_id
		WHERE c.user_id=? AND m.cookie_id=? AND m.chat_id=? AND ` + chatVisibleMessageFilter + `
			AND (LOWER(COALESCE(m.content,'')) LIKE ? ESCAPE '!' OR LOWER(COALESCE(m.sender_name,'')) LIKE ? ESCAPE '!')
		ORDER BY m.sent_at DESC,m.id DESC LIMIT ?`
	// rows、queryErr 保存会话内消息命中游标及查询失败原因。
	rows, queryErr := s.DB.QueryContext(ctx, queryText, userID, accountID, chatKey, true, pattern, pattern, limit)
	if queryErr != nil {
		return nil, queryErr
	}
	defer rows.Close()
	// messages 保存按消息时间倒序排列的会内命中。
	messages := make([]ChatMessage, 0, limit)
	for rows.Next() {
		// message 保存当前行映射得到的非敏感消息。
		var message ChatMessage
		// scanErr 保存当前消息行映射失败原因。
		if scanErr := scanChatMessage(rows, &message); scanErr != nil {
			return nil, scanErr
		}
		messages = append(messages, message)
	}
	return messages, rows.Err()
}

// ListStoredMessagesAround 使用 ctx 控制取消，以 userID 校验 cookieID/chatID 归属，anchorMessageID 定位本地主键，limit 限制切片总量。
// 返回时间正序上下文与前后剩余标志；锚点缺失或不可见返回 ErrNotFound，不访问平台。
func (s *ChatStore) ListStoredMessagesAround(ctx context.Context, userID int64, cookieID, chatID string, anchorMessageID int64, limit int) (ChatMessageWindow, error) {
	if s == nil || s.DB == nil {
		return ChatMessageWindow{}, errors.New("聊天存储未初始化")
	}
	// accountID、chatKey 是去除首尾空白后的账号与会话定位键。
	accountID, chatKey := strings.TrimSpace(cookieID), strings.TrimSpace(chatID)
	if userID <= 0 || accountID == "" || chatKey == "" || anchorMessageID <= 0 {
		return ChatMessageWindow{}, ErrChatConversationRequired
	}
	if limit <= 0 {
		limit = chatWindowDefaultLimit
	}
	if limit > chatWindowMaxLimit {
		limit = chatWindowMaxLimit
	}
	// window 保存最终按时间正序返回的锚点切片结果。
	window := ChatMessageWindow{AnchorMessageID: anchorMessageID}
	// anchorQuery 在用户归属与可见会话范围内读取锚点消息，越权标识无法定位上下文。
	anchorQuery := `SELECT ` + chatMessageSelectColumns + `
		FROM chat_messages m
		JOIN chat_sessions cs ON cs.cookie_id=m.cookie_id AND cs.chat_id=m.chat_id
		JOIN cookies c ON c.id=m.cookie_id
		WHERE c.user_id=? AND m.cookie_id=? AND m.chat_id=? AND m.id=? AND ` + chatVisibleMessageFilter
	// anchor 保存锚点消息本身的完整非敏感内容。
	var anchor ChatMessage
	// anchorErr 保存锚点消息读取结果，缺失时按未找到处理。
	anchorErr := scanChatMessage(s.DB.QueryRowContext(ctx, anchorQuery, userID, accountID, chatKey, anchorMessageID, true), &anchor)
	if errors.Is(anchorErr, sql.ErrNoRows) {
		return ChatMessageWindow{}, ErrNotFound
	}
	if anchorErr != nil {
		return ChatMessageWindow{}, anchorErr
	}
	// beforeLimit、afterLimit 是锚点前后各自需要的条数；锚点本身占用一条配额。
	beforeLimit, afterLimit := limit/2, limit-1-limit/2
	// beforeQuery 读取锚点之前的更早消息，多取一条用于判断是否还有更早历史。
	beforeQuery := `SELECT ` + chatMessageSelectColumns + `
		FROM chat_messages m
		JOIN chat_sessions cs ON cs.cookie_id=m.cookie_id AND cs.chat_id=m.chat_id
		JOIN cookies c ON c.id=m.cookie_id
		WHERE c.user_id=? AND m.cookie_id=? AND m.chat_id=? AND ` + chatVisibleMessageFilter + `
			AND (m.sent_at<? OR (m.sent_at=? AND m.id<?))
		ORDER BY m.sent_at DESC,m.id DESC LIMIT ?`
	// before、beforeErr 保存锚点之前的倒序消息及查询错误。
	before, beforeErr := s.queryChatMessages(ctx, beforeQuery, userID, accountID, chatKey, true, anchor.SentAt, anchor.SentAt, anchor.ID, beforeLimit+1)
	if beforeErr != nil {
		return ChatMessageWindow{}, beforeErr
	}
	// afterQuery 读取锚点之后的更新消息，多取一条用于判断是否还有更新历史。
	afterQuery := `SELECT ` + chatMessageSelectColumns + `
		FROM chat_messages m
		JOIN chat_sessions cs ON cs.cookie_id=m.cookie_id AND cs.chat_id=m.chat_id
		JOIN cookies c ON c.id=m.cookie_id
		WHERE c.user_id=? AND m.cookie_id=? AND m.chat_id=? AND ` + chatVisibleMessageFilter + `
			AND (m.sent_at>? OR (m.sent_at=? AND m.id>?))
		ORDER BY m.sent_at ASC,m.id ASC LIMIT ?`
	// after、afterErr 保存锚点之后的顺序消息及查询错误。
	after, afterErr := s.queryChatMessages(ctx, afterQuery, userID, accountID, chatKey, true, anchor.SentAt, anchor.SentAt, anchor.ID, afterLimit+1)
	if afterErr != nil {
		return ChatMessageWindow{}, afterErr
	}
	window.HasMoreBefore = len(before) > beforeLimit
	window.HasMoreAfter = len(after) > afterLimit
	if len(before) > beforeLimit {
		before = before[:beforeLimit]
	}
	if len(after) > afterLimit {
		after = after[:afterLimit]
	}
	// 前后切片分别按倒序和正序读取，这里统一反转为时间正序并拼接锚点。
	window.Messages = make([]ChatMessage, 0, len(before)+len(after)+1)
	// index 是从旧到新遍历锚点前消息的下标。
	for index := len(before) - 1; index >= 0; index-- {
		window.Messages = append(window.Messages, before[index])
	}
	window.Messages = append(window.Messages, anchor)
	window.Messages = append(window.Messages, after...)
	// session、sessionErr 读取会话摘要；会话不可见时保持零值，不影响消息切片返回。
	session, sessionErr := s.FindSession(ctx, userID, accountID, chatKey)
	if sessionErr == nil {
		window.Session = *session
	} else if !errors.Is(sessionErr, ErrNotFound) {
		return ChatMessageWindow{}, sessionErr
	}
	return window, nil
}

// queryChatMessages 执行消息查询并返回按 SQL 顺序扫描出的非敏感消息集合。
func (s *ChatStore) queryChatMessages(ctx context.Context, query string, args ...any) ([]ChatMessage, error) {
	// rows、queryErr 保存消息查询游标及执行失败原因。
	rows, queryErr := s.DB.QueryContext(ctx, query, args...)
	if queryErr != nil {
		return nil, queryErr
	}
	defer rows.Close()
	// messages 保存按 SQL 排序返回的消息集合。
	messages := make([]ChatMessage, 0, len(args))
	for rows.Next() {
		// message 保存当前行映射得到的非敏感消息。
		var message ChatMessage
		// scanErr 保存当前消息行映射失败原因。
		if scanErr := scanChatMessage(rows, &message); scanErr != nil {
			return nil, scanErr
		}
		messages = append(messages, message)
	}
	return messages, rows.Err()
}

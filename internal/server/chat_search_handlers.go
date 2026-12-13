package server

import (
	"errors"
	"net/http"
	"strings"
	chatapp "xianyu-go/internal/application/chat"
	"xianyu-go/internal/auth"
)

// chatSessionSearchHitResponse 是本地会话命中及匹配来源。
type chatSessionSearchHitResponse struct {
	// Session 是命中会话的非敏感摘要。
	Session chatSessionDTO `json:"session"`
	// MatchedFields 是匹配字段名称，无命中字段时为空数组。
	MatchedFields []string `json:"matched_fields"`
}

// chatMessageSearchHitResponse 是消息命中及所属会话。
type chatMessageSearchHitResponse struct {
	// Message 是已存消息正文与展示元数据。
	Message chatMessageDTO `json:"message"`
	// Session 是所属会话摘要，不远端补全身份。
	Session chatSessionDTO `json:"session"`
}

// chatSearchResponse 是跨账号本地检索的具名响应。
type chatSearchResponse struct {
	// Sessions 是会话命中，空集合输出数组。
	Sessions []chatSessionSearchHitResponse `json:"sessions"`
	// Messages 是消息命中，空集合输出数组。
	Messages []chatMessageSearchHitResponse `json:"messages"`
}

// chatConversationSearchResponse 是会话内本地消息搜索结果。
type chatConversationSearchResponse struct {
	// Messages 是倒序消息命中，空集合输出数组。
	Messages []chatMessageDTO `json:"messages"`
}

// writeChatSearchError 将 err 映射为稳定 HTTP 错误，w 接收统一响应，不暴露查询或正文。
func writeChatSearchError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, chatapp.ErrInvalidInput):
		writeErr(w, http.StatusBadRequest, "搜索参数无效")
	case errors.Is(err, chatapp.ErrSessionForbidden):
		writeErr(w, http.StatusForbidden, "无权访问该账号")
	case errors.Is(err, chatapp.ErrChatSessionNotFound):
		writeErr(w, http.StatusNotFound, "消息或会话不存在")
	case errors.Is(err, chatapp.ErrSessionUnavailable):
		writeErr(w, http.StatusServiceUnavailable, "本地搜索服务未启用")
	default:
		writeErr(w, http.StatusInternalServerError, "读取本地搜索结果失败")
	}
}

// searchChat 将 r 的本地检索条件交给 s 的应用端口，w 输出命中；不调用平台刷新或身份补全。
func (s *Server) searchChat(w http.ResponseWriter, r *http.Request) {
	// query、accountID、scope 是规范化后的关键词、可选账号与检索范围。
	query, accountID, scope := strings.TrimSpace(r.URL.Query().Get("q")), strings.TrimSpace(r.URL.Query().Get("account_id")), strings.TrimSpace(r.URL.Query().Get("scope"))
	if query == "" || (scope != "" && scope != "all" && scope != "sessions" && scope != "messages") {
		writeErr(w, http.StatusBadRequest, "关键词或搜索范围无效")
		return
	}
	if accountID != "" && !s.ownsAccount(r, accountID) {
		writeErr(w, http.StatusForbidden, "无权访问该账号")
		return
	}
	// session 是认证身份，仅使用本地用户标识隔离结果。
	session := auth.SessionFromContext(r.Context())
	// result、searchErr 是本地搜索结果与读取错误。
	result, searchErr := s.chatApplication().SearchChat(r.Context(), chatapp.SearchQuery{UserID: session.UserID, CookieID: accountID, Query: query, Scope: scope, Limit: atoiDefault(r.URL.Query().Get("limit"), 30)})
	if searchErr != nil {
		writeChatSearchError(w, searchErr)
		return
	}
	// response 预建空数组以保持无命中及未搜索类别的契约形状。
	response := chatSearchResponse{Sessions: make([]chatSessionSearchHitResponse, 0, len(result.Sessions)), Messages: make([]chatMessageSearchHitResponse, 0, len(result.Messages))}
	// hit 是当前会话命中，字段标签复制后避免 nil 编码。
	for _, hit := range result.Sessions {
		response.Sessions = append(response.Sessions, chatSessionSearchHitResponse{Session: newChatSessionDTOFromApplication(hit.Session), MatchedFields: append([]string{}, hit.MatchedFields...)})
	}
	// hit 是当前消息命中，不触发任何身份远端读取。
	for _, hit := range result.Messages {
		response.Messages = append(response.Messages, chatMessageSearchHitResponse{Message: newChatMessageDTOFromApplication(&hit.Message), Session: newChatSessionDTOFromApplication(hit.Session)})
	}
	writeJSON(w, http.StatusOK, response)
}

// searchChatConversationMessages 校验 r 的账号与会话后通过 s 本地检索，w 输出数组或统一错误。
func (s *Server) searchChatConversationMessages(w http.ResponseWriter, r *http.Request) {
	// accountID、chatID、query 是限定会话的账号、会话和关键词。
	accountID, chatID, query := strings.TrimSpace(r.URL.Query().Get("account_id")), strings.TrimSpace(r.URL.Query().Get("chat_id")), strings.TrimSpace(r.URL.Query().Get("q"))
	if !s.ownsAccount(r, accountID) {
		writeErr(w, http.StatusForbidden, "无权访问该账号")
		return
	}
	if chatID == "" || query == "" {
		writeErr(w, http.StatusBadRequest, "会话和关键词不能为空")
		return
	}
	// session 是认证身份，messages 与 searchErr 保存本地消息命中和读取错误。
	session := auth.SessionFromContext(r.Context())
	// messages、searchErr 仅由本地仓储产生，不调用刷新。
	messages, searchErr := s.chatApplication().SearchConversationMessages(r.Context(), session.UserID, accountID, chatID, query, atoiDefault(r.URL.Query().Get("limit"), 30))
	if searchErr != nil {
		writeChatSearchError(w, searchErr)
		return
	}
	writeJSON(w, http.StatusOK, chatConversationSearchResponse{Messages: newChatMessageDTOsFromApplication(messages)})
}

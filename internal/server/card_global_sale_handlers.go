package server

import (
	"mime"
	"net/http"
	"strconv"
	"strings"
	cardsapp "xianyu-go/internal/application/cards"
	"xianyu-go/internal/auth"
)

// parseGlobalSaleInput 从 r 解析跨卡密组筛选，w 接收校验错误；返回输入与是否允许继续，不记录卡密关键词。
func parseGlobalSaleInput(w http.ResponseWriter, r *http.Request) (cardsapp.GlobalSaleListInput, bool) {
	// query 保存本次查询参数，input 保存应用层具名筛选条件。
	query := r.URL.Query()
	// input 的分页默认值由应用层最终规范化。
	input := cardsapp.GlobalSaleListInput{CookieID: strings.TrimSpace(query.Get("account_id")), Status: query.Get("status"), OrderID: query.Get("order_id"), BuyerID: query.Get("buyer_id"), Search: query.Get("search"), Page: atoiDefault(query.Get("page"), 1), PageSize: atoiDefault(query.Get("page_size"), 20)}
	// field 是当前需要严格解析的数值筛选项与目标字段。
	for _, field := range []struct {
		// name 是查询参数名称。
		name string
		// target 指向该参数的应用层字段。
		target *int64
	}{{"card_id", &input.CardID}, {"start_at", &input.StartAt}, {"end_at", &input.EndAt}} {
		// text 是原始可选值，空串不限制该维度。
		text := query.Get(field.name)
		if text == "" {
			continue
		}
		// value、parseErr 是整数值与语法错误。
		value, parseErr := strconv.ParseInt(text, 10, 64)
		if parseErr != nil || (field.name == "card_id" && value <= 0) {
			writeErr(w, http.StatusBadRequest, "台账数值筛选参数无效")
			return cardsapp.GlobalSaleListInput{}, false
		}
		*field.target = value
	}
	return input, true
}

// authorizeGlobalSaleInput 通过 s 验证 r 用户对 input 中可选账号和卡密组的归属；w 输出稳定错误，返回是否可继续。
func (s *Server) authorizeGlobalSaleInput(w http.ResponseWriter, r *http.Request, input cardsapp.GlobalSaleListInput) bool {
	if input.CookieID != "" && !s.ownsAccount(r, input.CookieID) {
		writeErr(w, http.StatusForbidden, "无权访问该账号")
		return false
	}
	if input.CardID > 0 {
		// session 是当前认证用户，仅用于卡密归属读取。
		session := auth.SessionFromContext(r.Context())
		// cardErr 保存非敏感归属校验结果，卡密内容不进入错误。
		_, cardErr := s.cardsApplication().Get(r.Context(), session.UserID, input.CardID)
		if cardErr != nil {
			writeCardSaleError(w, cardErr, "校验卡密组失败")
			return false
		}
	}
	return true
}

// listAllCardSaleRecords 从 r 读取筛选并通过 s 查询当前用户全局台账，w 输出禁止缓存的分页或错误。
func (s *Server) listAllCardSaleRecords(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	// input、valid 保存严格解析后的筛选与是否可继续。
	input, valid := parseGlobalSaleInput(w, r)
	if !valid || !s.authorizeGlobalSaleInput(w, r, input) {
		return
	}
	// session 是当前认证身份。
	session := auth.SessionFromContext(r.Context())
	// result、listErr 是用户隔离分页与读取错误。
	result, listErr := s.cardsApplication().ListAllSaleRecords(r.Context(), session.UserID, input)
	if listErr != nil {
		writeCardSaleError(w, listErr, "读取售出台账失败")
		return
	}
	// totalPages 按规范化的正页大小计算总页数。
	totalPages := 0
	if result.PageSize > 0 {
		totalPages = int((result.Total + int64(result.PageSize) - 1) / int64(result.PageSize))
	}
	writeJSON(w, http.StatusOK, cardSaleRecordListResponse{Success: true, Data: newCardSaleRecordResponses(result.Records), Total: result.Total, Page: result.Page, PageSize: result.PageSize, TotalPages: totalPages})
}

// exportAllCardSaleRecords 从 r 读取筛选并通过 s 导出当前用户全局 CSV，w 禁止缓存且不记录正文。
func (s *Server) exportAllCardSaleRecords(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	// input、valid 保存筛选与解析结果。
	input, valid := parseGlobalSaleInput(w, r)
	if !valid || !s.authorizeGlobalSaleInput(w, r, input) {
		return
	}
	input.Page, input.PageSize = 0, 0
	// session 是认证身份，用于导出隔离。
	session := auth.SessionFromContext(r.Context())
	// export、exportErr 是 CSV 文件与生成错误，正文不进入日志或错误。
	export, exportErr := s.cardsApplication().ExportAllSold(r.Context(), session.UserID, input)
	if exportErr != nil {
		writeCardSaleError(w, exportErr, "导出售出台账失败")
		return
	}
	w.Header().Set("Content-Type", export.ContentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": export.Filename}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(export.Body)
}

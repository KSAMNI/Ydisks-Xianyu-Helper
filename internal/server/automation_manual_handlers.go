package server

import (
	"errors"
	"net/http"
	"strconv"

	automationapp "xianyu-go/internal/application/automation"
	"xianyu-go/internal/auth"
)

// manualRuleRunRequest 是聊天内人工触发自动化规则的 HTTP 请求 DTO。
type manualRuleRunRequest struct {
	// RuleID 是操作者在对话框中选择的已启用自动化规则标识，必须大于零。
	RuleID int64 `json:"rule_id"`
	// OrderID 是操作者填写的订单号；后端用它复核订单与规则是否属于同一账号。
	OrderID string `json:"order_id"`
}

// manualRuleRunResponse 是人工触发自动化规则的 HTTP 响应 DTO。
type manualRuleRunResponse struct {
	// Success 表示人工触发已经完成执行流程；动作失败时通过统一错误响应返回。
	Success bool `json:"success"`
	// Sent 是本次人工触发实际发送的卡密或消息条数。
	Sent int `json:"sent"`
	// Message 是面向操作者的结果说明，不包含卡密正文或账号凭证。
	Message string `json:"message"`
}

// runAutomationRuleManually 在聊天内对指定订单人工执行一条付款发货或评价赠品规则。
// 归属失败统一映射为 404，规则类型不支持映射为 400，重复触发映射为 409，避免前端猜测错误类别。
func (s *Server) runAutomationRuleManually(w http.ResponseWriter, r *http.Request) {
	// req 是人工触发请求的具名传输 DTO。
	var req manualRuleRunRequest
	// 请求体解码失败时返回统一 400；非法 JSON、超大正文或多余字段都在此被拒绝。
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	// sess 是当前登录用户会话，规则归属必须与之一致。
	sess := auth.SessionFromContext(r.Context())
	// sent、err 保存人工触发实际发送数量及失败原因。
	sent, err := s.automationManualRunApplication().Run(r.Context(), sess.UserID, req.RuleID, req.OrderID)
	if err != nil {
		switch {
		case errors.Is(err, automationapp.ErrInvalidInput):
			writeErr(w, http.StatusBadRequest, "请选择规则并填写有效订单号")
		case errors.Is(err, automationapp.ErrRuleNotFound):
			writeErr(w, http.StatusNotFound, "自动化规则或订单不存在")
		case errors.Is(err, automationapp.ErrManualRuleUnsupported):
			writeErr(w, http.StatusBadRequest, automationapp.ErrManualRuleUnsupported.Error())
		case errors.Is(err, automationapp.ErrManualRuleActive):
			writeErr(w, http.StatusConflict, automationapp.ErrManualRuleActive.Error())
		default:
			writeErr(w, http.StatusInternalServerError, "手动触发自动化规则失败")
		}
		return
	}
	writeJSON(w, http.StatusOK, manualRuleRunResponse{
		Success: true,
		Sent:    sent,
		Message: "已发送 " + strconv.Itoa(sent) + " 条",
	})
}

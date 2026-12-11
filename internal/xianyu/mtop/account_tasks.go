package mtop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"xianyu-go/internal/xianyu/protocol"
)

// RateCreateAPI 用于本次流程后续判断的RateCreateAPI
const (
	RateCreateAPI       = "https://h5api.m.goofish.com/h5/mtop.taobao.idle.rate.create/4.0/"
	PolishItemAPI       = "https://h5api.m.goofish.com/h5/mtop.taobao.idle.item.polish/2.0/"
	PolishItemBackupAPI = "https://h5api.m.goofish.com/h5/mtop.idle.item.polish/1.0/"
)

// RequireFlowerAPI 是卖家发送求小红花卡片端点，与评价接口相互独立。
const RequireFlowerAPI = "https://h5api.m.goofish.com/h5/mtop.taobao.idlemessage.red.flower/1.0/"

// RequireFlower 为 tradeID 订单发送一次求花卡片；cookiesStr 是仅请求作用域使用的凭证，ctx 提供统一账号节流及取消。
// 只发送一次 HTTP 请求，不在 Token、风控或未知结果时重发；调用方必须保留幂等和人工核对事实。
func (c *ClientImpl) RequireFlower(ctx context.Context, cookiesStr, tradeID string) (*AccountTaskResult, error) {
	tradeID = strings.TrimSpace(tradeID)
	if tradeID == "" {
		return nil, fmt.Errorf("订单号不能为空")
	}
	// decoded、updated 和 requestErr 是单次平台响应、会话更新及传输错误。
	decoded, updated, requestErr := c.accountTaskRequestOnce(ctx, cookiesStr, RequireFlowerAPI,
		"mtop.taobao.idlemessage.red.flower", "1.0", map[string]any{"orderId": tradeID}, "https://www.goofish.com/")
	if requestErr != nil {
		return nil, requestErr
	}
	if !hasMTopSuccess(decoded.Ret) {
		return nil, c.mtopResponseFailure("mtop.taobao.idlemessage.red.flower", http.StatusOK, decoded.Ret, "")
	}
	return &AccountTaskResult{Success: true, Message: firstRet(decoded.Ret), UpdatedCookies: updated}, nil
}

// IsRequireFlowerRejectedErr 只识别平台明确的业务拒绝；网络、会话、Token 和风控均不能据此认定未发送。
func IsRequireFlowerRejectedErr(err error) bool {
	if err == nil || IsSessionExpiredErr(err) || IsRiskVerificationErr(err) || IsMTopTokenExpiredErr(err) {
		return false
	}
	// kind 与 classified 是结构化平台错误类别及可信分类标志。
	kind, classified := MTopErrorKindOf(err)
	return classified && kind == MTopErrorBusiness
}

// AccountTaskResult 用于本次流程后续判断的账号任务结果
type AccountTaskResult struct {
	Success        bool
	Message        string
	UpdatedCookies string
}

// RateBuyer 封装Rate买家业务协调。
func (c *ClientImpl) RateBuyer(ctx context.Context, cookiesStr, tradeID, feedback string) (*AccountTaskResult, error) {
	feedback = strings.TrimSpace(feedback)
	if feedback == "" {
		feedback = "不错的买家，交易愉快"
	}
	// decoded、updated、err 用于本次流程后续判断的decoded、updated、err
	decoded, updated, err := c.accountTaskRequest(ctx, cookiesStr, firstNonEmptyURL(c.RateCreateURL, RateCreateAPI),
		"mtop.taobao.idle.rate.create", "4.0", map[string]any{
			"tradeId": tradeID, "rate": 1, "feedback": feedback, "createOrAppend": 0,
		}, "https://www.goofish.com/")
	if err != nil {
		return nil, err
	}
	return &AccountTaskResult{Success: true, Message: firstRet(decoded.Ret), UpdatedCookies: updated}, nil
}

// rateBizRejected 判断评价接口错误是否同时包含平台业务错误码 FAIL_BIZ_BAD_REQUEST 与任一给定原因文案。
// 优先读取结构化 MTopResponseError.Ret，避免依赖展示文本；同时兼容测试替身或历史调用方只返回错误文本的场景，
// 且无论哪种来源都必须同时出现错误码和原因，只有原因文案不算命中。
func rateBizRejected(err error, reasons ...string) bool {
	if err == nil {
		return false
	}
	// matches 判断单条错误文本是否同时含业务错误码和任一原因文案。
	matches := func(text string) bool {
		// normalized 是小写副本，用于兼容错误码大小写差异。
		normalized := strings.ToLower(text)
		if !strings.Contains(normalized, "fail_biz_bad_request") {
			return false
		}
		// reason 是候选的平台面向用户的业务原因。
		for _, reason := range reasons {
			if strings.Contains(normalized, reason) {
				return true
			}
		}
		return false
	}
	// responseErr 保存统一 MTOP 错误中的原始 ret。
	var responseErr *MTopResponseError
	if errors.As(err, &responseErr) {
		// ret 表示平台返回的一条错误标记，包含错误码和面向用户的业务原因。
		for _, ret := range responseErr.Ret {
			if matches(ret) {
				return true
			}
		}
	}
	return matches(err.Error())
}

// IsRateOrderExpiredErr 判断评价接口是否明确拒绝超过平台评价期限的订单；该错误属于永久业务失败，不应再次请求评价接口。
func IsRateOrderExpiredErr(err error) bool {
	return rateBizRejected(err, "超出30天的订单不允许评价", "超过30天的订单不允许评价")
}

// IsRateAlreadyRatedErr 判断评价接口是否明确返回订单已经评价过；订单的评价目标已经达成，调用方应按成功收口而不是重试。
func IsRateAlreadyRatedErr(err error) bool {
	return rateBizRejected(err, "您已经评价过了", "已经评价过")
}

// IsRateOrderNotRateableErr 判断评价接口是否明确返回当前订单不能评价（平台状态不允许）；属于永久业务失败，不应再次请求。
func IsRateOrderNotRateableErr(err error) bool {
	return rateBizRejected(err, "当前订单不能评价")
}

// PolishItem 封装Polish商品业务协调。
func (c *ClientImpl) PolishItem(ctx context.Context, cookiesStr, itemID string) (*AccountTaskResult, error) {
	// decoded、updated、err 用于本次流程后续判断的decoded、updated、err
	decoded, updated, err := c.accountTaskRequest(ctx, cookiesStr, firstNonEmptyURL(c.PolishItemURL, PolishItemAPI),
		"mtop.taobao.idle.item.polish", "2.0", map[string]any{"itemId": itemID}, "https://www.goofish.com/")
	if err == nil {
		return &AccountTaskResult{Success: true, Message: firstRet(decoded.Ret), UpdatedCookies: updated}, nil
	}
	if duplicatePolishError(err) {
		return &AccountTaskResult{Success: true, Message: "商品今天已经擦亮", UpdatedCookies: updated}, nil
	}
	if IsSessionExpiredErr(err) || IsRiskVerificationErr(err) {
		return nil, err
	}
	// primaryErr 用于本次流程后续判断的primaryErr
	primaryErr := err
	if strings.TrimSpace(updated) == "" {
		updated = cookiesStr
	}
	// decoded、backupUpdated、backupErr 用于本次流程后续判断的decoded、backupUpdated、backupErr
	decoded, backupUpdated, backupErr := c.accountTaskRequest(ctx, updated,
		firstNonEmptyURL(c.PolishItemBackupURL, PolishItemBackupAPI), "mtop.idle.item.polish", "1.0",
		map[string]any{"itemId": itemID}, "https://www.goofish.com/")
	if backupErr == nil {
		return &AccountTaskResult{Success: true, Message: firstRet(decoded.Ret), UpdatedCookies: backupUpdated}, nil
	}
	if duplicatePolishError(backupErr) {
		return &AccountTaskResult{Success: true, Message: "商品今天已经擦亮", UpdatedCookies: backupUpdated}, nil
	}
	return nil, fmt.Errorf("擦亮主接口失败: %v；备用接口失败: %w", primaryErr, backupErr)
}

// duplicatePolishError 封装duplicatePolish错误业务协调。
func duplicatePolishError(err error) bool {
	if err == nil {
		return false
	}
	// msg 用于本次流程后续判断的msg
	msg := err.Error()
	return strings.Contains(msg, "IDLEITEM_POLISH_AGAIN") || strings.Contains(msg, "已经擦亮") ||
		strings.Contains(msg, "POLISH_DUPLICATE") || strings.Contains(msg, "一天只能擦亮一次")
}

// accountTaskResponse 用于本次流程后续判断的账号任务响应
type accountTaskResponse struct {
	Ret  []string       `json:"ret"`
	Data map[string]any `json:"data"`
}

// accountTaskRequest 封装账号任务请求业务协调。
func (c *ClientImpl) accountTaskRequest(ctx context.Context, cookiesStr, endpoint, api, version string, data map[string]any, referer string) (*accountTaskResponse, string, error) {
	// current 用于本次流程后续判断的current
	current := cookiesStr
	if // session 用于本次流程后续判断的会话
	session := cookieSessionFromContext(ctx); session != nil {
		current, _, _ = session.State()
	}
	// lastFailure 保存最后一次可诊断的 MTOP 失败，供 Token 重试耗尽时返回完整原因。
	var lastFailure error
	// tokenRefreshed 标记本次业务请求是否已经完成签名 Cookie 轮换，供成功重试日志区分首次请求。
	tokenRefreshed := false
	for // attempt 用于本次流程后续判断的尝试次数
	attempt := 0; attempt < 3; attempt++ {
		// previousCookies 记录本次请求前的 Cookie，用于判断响应是否已完成 Token 轮换。
		previousCookies := current
		// decoded、updated、err 用于本次流程后续判断的decoded、updated、err
		decoded, updated, err := c.accountTaskRequestOnce(ctx, current, endpoint, api, version, data, referer)
		// failure 保存本次响应的统一失败分类；成功响应仍沿用原有直接返回路径。
		failure := err
		if err == nil {
			if hasMTopSuccess(decoded.Ret) {
				if tokenRefreshed {
					c.logInfo("MTOP Token 刷新后业务接口重试成功", "api", api, "attempt", attempt+1)
				}
				return decoded, updated, nil
			}
			failure = c.mtopResponseFailure(api, http.StatusOK, decoded.Ret, "")
		}
		lastFailure = failure
		if !IsMTopTokenExpiredErr(failure) {
			return nil, updated, failure
		}
		if updated != "" {
			current = updated
		}
		if mtopTokenCookieChanged(previousCookies, current) {
			tokenRefreshed = true
			c.logInfo("MTOP Token 刷新成功", "api", api, "source", "业务接口响应 Cookie")
		} else {
			// refreshed、refreshErr 用于本次流程后续判断的refreshed、refreshErr
			refreshed, refreshErr := c.RefreshTokenContext(ctx, current)
			if refreshErr != nil {
				return nil, current, fmt.Errorf("刷新 mtop token: %w", refreshErr)
			}
			if refreshed == nil || !mtopTokenCookieChanged(current, refreshed.UpdatedCookies) {
				// tokenRefreshErr 保留原始 Token 过期分类，让上层进入账号级恢复而不是重复发送同一旧签名。
				tokenRefreshErr := fmt.Errorf("%s token 刷新成功但签名 Cookie 未轮换", api)
				return nil, current, errors.Join(failure, tokenRefreshErr)
			}
			current = refreshed.UpdatedCookies
			tokenRefreshed = true
			c.logInfo("MTOP Token 刷新成功", "api", api, "source", "Token 接口")
		}
		if // err 用于本次流程后续判断的err
		err := sleepCtx(ctx, MTopRetryGap); err != nil {
			return nil, current, err
		}
	}
	return nil, current, fmt.Errorf("%s token 重试失败: %w", api, lastFailure)
}

// accountTaskRequestOnce 封装账号任务请求Once业务协调。
func (c *ClientImpl) accountTaskRequestOnce(ctx context.Context, cookiesStr, endpoint, api, version string, data map[string]any, referer string) (*accountTaskResponse, string, error) {
	// signingCookies、requestCookies 用于本次流程后续判断的signingCookies、requestCookies
	signingCookies, requestCookies := mtopRequestCookies(ctx, cookiesStr, referer, endpoint)
	// token 用于本次流程后续判断的令牌
	token := protocol.SignToken(signingCookies)
	if token == "" {
		// 缺少签名令牌属于可由协议续期恢复的凭证状态；保留接口名称便于诊断。
		return nil, cookiesStr, &MTopResponseError{Kind: MTopErrorTokenExpired, API: api, Detail: "cookie 缺少 _m_h5_tk"}
	}
	// rawData、err 用于本次流程后续判断的原始Data、err
	rawData, err := json.Marshal(data)
	if err != nil {
		return nil, cookiesStr, err
	}
	// dataVal 用于本次流程后续判断的数据Val
	dataVal := string(rawData)
	// t 用于本次流程后续判断的t
	t := strconv.FormatInt(time.Now().UnixMilli(), 10)
	// sign 用于本次流程后续判断的sign
	sign := protocol.GenerateSign(t, token, dataVal)
	// query 用于本次流程后续判断的查询
	query := url.Values{}
	query.Set("jsv", "2.7.2")
	query.Set("appKey", protocol.SignAppKey)
	query.Set("t", t)
	query.Set("sign", sign)
	query.Set("v", version)
	// responseType 用于本次流程后续判断的响应类型
	responseType := "originaljson"
	query.Set("type", responseType)
	query.Set("accountSite", "xianyu")
	query.Set("dataType", "json")
	query.Set("timeout", "20000")
	query.Set("api", api)
	query.Set("sessionOption", "AutoLoginOnly")
	if api == "mtop.taobao.idlemessage.pc.user.query" {
		query.Set("spm_cnt", "a21ybx.im.0.0")
		query.Set("spm_pre", "a21ybx.home.sidebar.2.4c053da6MpVe1m")
		query.Set("log_id", "4c053da6MpVe1m")
	}
	if api == "mtop.taobao.idle.item.polish" || api == "mtop.idle.item.polish" {
		query.Set("spm_cnt", "a21ybx.item.0.0")
		query.Set("spm_pre", "a21ybx.personal.feeds.1.42f86ac21eZ9zd")
		query.Set("log_id", "42f86ac21eZ9zd")
	}
	// req、err 用于本次流程后续判断的req、err
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint+"?"+query.Encode(),
		strings.NewReader("data="+url.QueryEscape(dataVal)))
	if err != nil {
		return nil, cookiesStr, err
	}
	setCommonHeaders(req, requestCookies)
	req.Header.Set("Referer", referer)
	if // parsedReferer、parseErr 用于本次流程后续判断的解析结果Referer、parseErr
	parsedReferer, parseErr := url.Parse(referer); parseErr == nil && parsedReferer.Scheme != "" && parsedReferer.Host != "" {
		req.Header.Set("Origin", parsedReferer.Scheme+"://"+parsedReferer.Host)
	}
	// resp、err 用于本次流程后续判断的resp、err
	resp, err := c.httpClientWithTimeout(25 * time.Second).Do(req)
	if err != nil {
		return nil, cookiesStr, err
	}
	defer resp.Body.Close()
	// updated 用于本次流程后续判断的updated
	updated := absorbMTopResponseCookies(ctx, cookiesStr, resp)
	// raw、err 用于本次流程后续判断的raw、err
	raw, err := readMTopBody(resp)
	if err != nil {
		return nil, updated, c.mtopResponseFailureWithCause(api, resp.StatusCode, nil, "读取响应失败", err)
	}
	// decoded 用于本次流程后续判断的decoded
	var decoded accountTaskResponse
	if // err 用于本次流程后续判断的err
	err := json.Unmarshal(raw, &decoded); err != nil {
		return nil, updated, c.mtopResponseFailureWithCause(api, resp.StatusCode, nil, "JSON 解析失败", err)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, updated, c.mtopResponseFailure(api, resp.StatusCode, decoded.Ret, "HTTP 状态异常")
	}
	return &decoded, updated, nil
}

// firstRet 封装firstRet业务协调。
func firstRet(ret []string) string {
	if len(ret) == 0 {
		return "未知响应"
	}
	return ret[0]
}

// firstNonEmptyURL 封装firstNonEmptyURL业务协调。
func firstNonEmptyURL(configured, fallback string) string {
	if strings.TrimSpace(configured) != "" {
		return configured
	}
	return fallback
}

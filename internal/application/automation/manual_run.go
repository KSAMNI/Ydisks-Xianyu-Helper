package automation

import (
	"context"
	"errors"
	"strings"
)

// ErrManualRuleUnsupported 表示该规则类型不开放人工触发；当前只允许付款发货与评价赠品两类规则。
var ErrManualRuleUnsupported = errors.New("该规则类型不支持手动触发")

// ErrManualRuleActive 表示同一订单同一规则已有待核对的人工运行，重复触发会重复发送卡密或消息。
var ErrManualRuleActive = errors.New("该订单已有同一规则的人工运行，请先在自动化异常中核对结果")

// ManualRunRepository 定义人工触发规则用例所需的最小持久化与执行端口。
// 实现必须自行完成规则归属、订单归属与账号一致性校验，并返回实际发送数量。
type ManualRunRepository interface {
	// RunManualRule 执行一条人工触发规则；userID 与 ruleID 必须大于零，orderID 已去除首尾空白。
	RunManualRule(ctx context.Context, userID, ruleID int64, orderID string) (int, error)
}

// ManualRunService 编排聊天内人工触发自动化规则，不持有 HTTP 请求、数据库连接或平台客户端。
type ManualRunService struct {
	// repository 是调用方注入的人工触发端口；为空时所有调用返回参数错误。
	repository ManualRunRepository
}

// NewManualRunService 构造人工触发规则应用服务；空端口会在调用期被判定为参数错误。
func NewManualRunService(repository ManualRunRepository) *ManualRunService {
	return &ManualRunService{repository: repository}
}

// Run 校验人工触发输入后交给端口执行。
// 输入缺失返回 ErrInvalidInput；其余错误（规则不存在、规则类型不支持、已有运行）按原样透传，供 transport 层映射状态码。
func (s *ManualRunService) Run(ctx context.Context, userID, ruleID int64, orderID string) (int, error) {
	if s == nil || s.repository == nil || userID <= 0 || ruleID <= 0 {
		return 0, ErrInvalidInput
	}
	// normalizedOrderID 是去除首尾空白后的订单号；空值表示操作者没有提供可靠订单身份。
	normalizedOrderID := strings.TrimSpace(orderID)
	if normalizedOrderID == "" {
		return 0, ErrInvalidInput
	}
	return s.repository.RunManualRule(ctx, userID, ruleID, normalizedOrderID)
}

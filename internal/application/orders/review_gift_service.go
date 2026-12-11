package orders

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// ErrReviewGiftAlreadySent 表示已处理、在途、取消或未知结果的赠品不能重复人工执行。
var ErrReviewGiftAlreadySent = errors.New("该订单的评价赠品已处理，不会重复发送")

// ErrReviewGiftRetryPending 表示确定失败的既有运行等待原恢复规则处理。
var ErrReviewGiftRetryPending = errors.New("上次评价赠品发送失败，系统会按既有恢复规则处理")

// ErrReviewGiftNoRule 表示未匹配启用的评价赠品规则。
var ErrReviewGiftNoRule = errors.New("未匹配到启用的评价后发送赠品规则")

// ErrReviewGiftNotEligible 表示订单状态、账号或身份不允许人工补发。
var ErrReviewGiftNotEligible = errors.New("订单不满足补发评价赠品的条件")

// ReviewGiftOutcome 汇总明确人工确认产生的本次执行结果，不公开发送内容。
type ReviewGiftOutcome struct {
	// Started 是实际取得执行权的规则数量。
	Started int
	// Queued 表示至少一条动作已入延迟队列。
	Queued bool
}

// ReviewGiftRepository 只提供本地非敏感归属和订单读取能力。
type ReviewGiftRepository interface {
	// ListOwnedIDs 返回 userID 的账号标识，ctx 控制读取。
	ListOwnedIDs(ctx context.Context, userID int64) ([]string, error)
	// GetOrder 读取 orderID 最新订单，ctx 控制读取，缺失返回 ErrNotFound。
	GetOrder(ctx context.Context, orderID string) (*Order, error)
}

// ReviewGiftRuntime 提供明确人工赠品执行端口，不允许应用层访问平台客户端。
type ReviewGiftRuntime interface {
	// AutomationReady 判断自动化依赖是否已装配。
	AutomationReady() bool
	// AccountRunning 判断 cookieID 账号是否在线可发送。
	AccountRunning(cookieID string) bool
	// ManualReviewGift 对 order 执行赠品，ctx 控制取消，共用平台评价运行幂等键。
	ManualReviewGift(ctx context.Context, order *Order) (ReviewGiftOutcome, error)
}

// ReviewGiftService 校验操作者权限和账号在线，调用运行时再次复核身份与停用门禁。
type ReviewGiftService struct {
	// repository 是本地授权和订单读取端口。
	repository ReviewGiftRepository
	// runtime 是既有赠品运行协调器适配端口。
	runtime ReviewGiftRuntime
}

// NewReviewGiftService 用 repository/runtime 构造服务，不启动后台任务。
func NewReviewGiftService(repository ReviewGiftRepository, runtime ReviewGiftRuntime) *ReviewGiftService {
	return &ReviewGiftService{repository: repository, runtime: runtime}
}

// SendReviewGift 为 s 按明确人工操作执行 userID 的 orderID 赠品；ctx 控制所有读取和执行。
// 越权或缺失返回 ErrNotFound，基础设施错误不隐藏为不存在，账号离线返回资格拒绝，不请求 MTOP。
func (s *ReviewGiftService) SendReviewGift(ctx context.Context, userID int64, orderID string) (ReviewGiftOutcome, error) {
	if s == nil || s.repository == nil || s.runtime == nil {
		return ReviewGiftOutcome{}, errors.New("补发评价赠品依赖未初始化")
	}
	orderID = strings.TrimSpace(orderID)
	if userID <= 0 || orderID == "" {
		return ReviewGiftOutcome{}, ErrNotFound
	}
	// order、readErr 是最新本地订单与读取错误，非缺失错误不得伪装成授权结果。
	order, readErr := s.repository.GetOrder(ctx, orderID)
	if readErr != nil {
		return ReviewGiftOutcome{}, readErr
	}
	if order == nil {
		return ReviewGiftOutcome{}, ErrNotFound
	}
	// owned、ownedErr 是操作者账号标识和读取结果，不读取任何 Cookie。
	owned, ownedErr := s.repository.ListOwnedIDs(ctx, userID)
	if ownedErr != nil {
		return ReviewGiftOutcome{}, ownedErr
	}
	if !containsOwnedCookieID(owned, order.CookieID) {
		return ReviewGiftOutcome{}, ErrNotFound
	}
	if !s.runtime.AutomationReady() {
		return ReviewGiftOutcome{}, errors.New("自动化中心未初始化")
	}
	if !s.runtime.AccountRunning(order.CookieID) {
		return ReviewGiftOutcome{}, fmt.Errorf("%w：订单所属账号未在线", ErrReviewGiftNotEligible)
	}
	return s.runtime.ManualReviewGift(ctx, order)
}

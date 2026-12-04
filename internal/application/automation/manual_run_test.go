package automation

import (
	"context"
	"errors"
	"testing"
)

// fakeManualRunRepository 记录人工触发端口收到的参数并返回预设结果。
type fakeManualRunRepository struct {
	// gotUserID 是最近一次调用收到的用户标识。
	gotUserID int64
	// gotRuleID 是最近一次调用收到的规则标识。
	gotRuleID int64
	// gotOrderID 是最近一次调用收到的已去空白订单号。
	gotOrderID string
	// sent 是预设的实际发送数量。
	sent int
	// err 是预设的执行失败原因。
	err error
	// calls 记录端口被调用的次数，用于确认非法输入不会触达执行层。
	calls int
}

// RunManualRule 返回预设结果并记录调用参数。
func (f *fakeManualRunRepository) RunManualRule(_ context.Context, userID, ruleID int64, orderID string) (int, error) {
	f.calls++
	f.gotUserID, f.gotRuleID, f.gotOrderID = userID, ruleID, orderID
	return f.sent, f.err
}

// TestManualRunServiceValidatesInput 覆盖人工触发应用服务的输入校验分支。
func TestManualRunServiceValidatesInput(t *testing.T) {
	// repository 是记录调用参数的端口替身，用于确认非法输入不会触达执行层。
	repository := &fakeManualRunRepository{sent: 2}
	// service 是使用该端口构造的人工触发应用服务。
	service := NewManualRunService(repository)
	// invalidCases 保存应被拒绝的输入组合及其说明。
	invalidCases := []struct {
		// name 是失败输出使用的场景名称。
		name string
		// userID、ruleID 与 orderID 是当前场景的调用参数。
		userID, ruleID int64
		orderID        string
	}{
		{name: "零用户", userID: 0, ruleID: 1, orderID: "order-1"},
		{name: "零规则", userID: 1, ruleID: 0, orderID: "order-1"},
		{name: "空订单号", userID: 1, ruleID: 1, orderID: "   "},
	}
	// invalidCase 是当前待验证的非法输入组合，循环内直接使用每轮独立变量。
	for _, invalidCase := range invalidCases {
		t.Run(invalidCase.name, func(t *testing.T) {
			// sent、err 保存非法输入下的返回值，必须为参数错误且不触达端口。
			sent, err := service.Run(context.Background(), invalidCase.userID, invalidCase.ruleID, invalidCase.orderID)
			if !errors.Is(err, ErrInvalidInput) || sent != 0 {
				t.Fatalf("非法输入应返回 ErrInvalidInput, got sent=%d err=%v", sent, err)
			}
		})
	}
	if repository.calls != 0 {
		t.Fatalf("非法输入不得调用执行端口, calls=%d", repository.calls)
	}
	// nilSent、nilServiceErr 保存空服务实例的返回值，必须为参数错误。
	nilSent, nilServiceErr := (*ManualRunService)(nil).Run(context.Background(), 1, 1, "order-1")
	if !errors.Is(nilServiceErr, ErrInvalidInput) || nilSent != 0 {
		t.Fatalf("空服务应返回 ErrInvalidInput, got sent=%d err=%v", nilSent, nilServiceErr)
	}
	// emptySent、emptyRepositoryErr 保存空端口服务的返回值，必须为参数错误。
	emptySent, emptyRepositoryErr := NewManualRunService(nil).Run(context.Background(), 1, 1, "order-1")
	if !errors.Is(emptyRepositoryErr, ErrInvalidInput) || emptySent != 0 {
		t.Fatalf("空端口应返回 ErrInvalidInput, got sent=%d err=%v", emptySent, emptyRepositoryErr)
	}
}

// TestManualRunServicePassesThroughResults 覆盖成功透传、订单号规范化与错误原样透传。
func TestManualRunServicePassesThroughResults(t *testing.T) {
	// repository 是返回成功结果的端口替身。
	repository := &fakeManualRunRepository{sent: 3}
	// service 是使用该端口构造的人工触发应用服务。
	service := NewManualRunService(repository)
	// sent、err 保存合法输入下的执行结果。
	sent, err := service.Run(context.Background(), 7, 11, "  order-1  ")
	if err != nil || sent != 3 {
		t.Fatalf("合法输入应透传端口结果, got sent=%d err=%v", sent, err)
	}
	if repository.gotUserID != 7 || repository.gotRuleID != 11 || repository.gotOrderID != "order-1" {
		t.Fatalf("端口参数不符合预期: %+v", repository)
	}

	// activeRepository 是返回“已有运行”错误的端口替身，用于确认错误不被改写。
	activeRepository := &fakeManualRunRepository{err: ErrManualRuleActive}
	// activeSent、activeErr 保存端口返回的重复触发错误，必须原样透传。
	activeSent, activeErr := NewManualRunService(activeRepository).Run(context.Background(), 7, 11, "order-1")
	if !errors.Is(activeErr, ErrManualRuleActive) || activeSent != 0 {
		t.Fatalf("重复触发错误必须原样透传, got sent=%d err=%v", activeSent, activeErr)
	}
}

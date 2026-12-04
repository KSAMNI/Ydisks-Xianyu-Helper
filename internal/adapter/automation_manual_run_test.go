package adapter

import (
	"context"
	"errors"
	"fmt"
	"testing"

	automationapp "xianyu-go/internal/application/automation"
	"xianyu-go/internal/automation"
	"xianyu-go/internal/db"
)

// manualRunTestRule 创建一条指定账号与触发类型的人工触发规则，返回规则标识。
func manualRunTestRule(t *testing.T, store *db.Store, userID int64, cookieID, triggerType string) int64 {
	t.Helper()
	// ruleID、err 保存规则创建结果及失败原因。
	ruleID, err := store.Automation.Create(context.Background(), db.AutomationRuleInput{
		UserID: userID, CookieID: cookieID, ItemID: "item-1", Name: "人工触发测试规则",
		TriggerType: triggerType, Enabled: true, Priority: 100, ConfigJSON: "{}", SKUMigrationStatus: "ready",
	})
	if err != nil {
		t.Fatalf("创建测试规则失败: %v", err)
	}
	return ruleID
}

// TestRunManualRuleOwnership 覆盖规则与订单归属校验，以及不支持触发类型的错误转换。
func TestRunManualRuleOwnership(t *testing.T) {
	// store、cleanup 分别是带管理员账号与 cookie 夹具的测试数据库和释放函数。
	store, cleanup := newAdapterTestStore(t)
	defer cleanup()
	// ctx 是本次测试共用的数据库上下文。
	ctx := context.Background()
	// admin、adminErr 保存测试管理员账号及查询失败原因。
	admin, adminErr := store.Users.GetByUsername(ctx, "admin")
	if adminErr != nil || admin == nil {
		t.Fatalf("读取测试管理员失败: %v", adminErr)
	}
	// orderErr 表示测试订单写入结果；订单与规则同账号时后续校验才会继续。
	if orderErr := store.Orders.Upsert(ctx, "order-1", db.OrderUpsertOpts{ItemID: "item-1", BuyerID: "buyer-1", CookieID: "cid", OrderStatus: "completed", Quantity: "1", Amount: "10.00"}); orderErr != nil {
		t.Fatalf("创建测试订单失败: %v", orderErr)
	}
	// otherCookieErr 表示第二个账号凭证写入结果；订单表通过外键约束引用账号凭证，跨账号订单必须先有凭证。
	if otherCookieErr := store.Cookies.Save(ctx, "other-cid", "unb=2; _m_h5_tk=tk2;", admin.ID); otherCookieErr != nil {
		t.Fatalf("创建跨账号测试凭证失败: %v", otherCookieErr)
	}
	// otherOrderErr 表示另一账号订单写入结果，用于验证跨账号不可见。
	if otherOrderErr := store.Orders.Upsert(ctx, "order-2", db.OrderUpsertOpts{ItemID: "item-1", BuyerID: "buyer-2", CookieID: "other-cid", OrderStatus: "completed", Quantity: "1", Amount: "10.00"}); otherOrderErr != nil {
		t.Fatalf("创建跨账号测试订单失败: %v", otherOrderErr)
	}
	// repository 是使用真实数据库与自动化中心构造的人工触发适配器。
	repository := NewAutomationManualRunRepository(store, automation.New(store, nil, nil))
	// unsupportedRuleID 是触发类型不允许人工触发的规则，用于验证错误语义转换。
	unsupportedRuleID := manualRunTestRule(t, store, admin.ID, "cid", "order_created")
	// validRuleID 是允许人工触发类型的规则，用于验证订单归属分支。
	validRuleID := manualRunTestRule(t, store, admin.ID, "cid", "buyer_reviewed")

	// cases 保存每个归属场景及其期望的应用层错误。
	cases := []struct {
		// name 是失败输出使用的场景名称。
		name string
		// userID、ruleID 与 orderID 是当前场景的调用参数。
		userID, ruleID int64
		orderID        string
		// want 是期望命中的应用层错误；nil 表示只要求不返回归属错误。
		want error
	}{
		{name: "规则不存在", userID: admin.ID, ruleID: 999999, orderID: "order-1", want: automationapp.ErrRuleNotFound},
		{name: "规则不属于当前用户", userID: admin.ID + 1, ruleID: unsupportedRuleID, orderID: "order-1", want: automationapp.ErrRuleNotFound},
		{name: "订单不存在", userID: admin.ID, ruleID: unsupportedRuleID, orderID: "missing-order", want: automationapp.ErrRuleNotFound},
		{name: "订单属于其他账号", userID: admin.ID, ruleID: validRuleID, orderID: "order-2", want: automationapp.ErrRuleNotFound},
		{name: "规则类型不支持人工触发", userID: admin.ID, ruleID: unsupportedRuleID, orderID: "order-1", want: automationapp.ErrManualRuleUnsupported},
	}
	// testCase 是当前待验证的归属场景，循环内直接使用每轮独立变量。
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			// sent、err 保存适配器返回值；失败场景不应产生发送数量。
			sent, err := repository.RunManualRule(ctx, testCase.userID, testCase.ruleID, testCase.orderID)
			if !errors.Is(err, testCase.want) || sent != 0 {
				t.Fatalf("期望 %v, got sent=%d err=%v", testCase.want, sent, err)
			}
		})
	}
}

// TestTranslateManualRuleError 覆盖自动化中心错误到应用层错误的语义转换。
func TestTranslateManualRuleError(t *testing.T) {
	// translated 是空错误转换结果，必须保持 nil。
	if translated := translateManualRuleError(nil); translated != nil {
		t.Fatalf("空错误应原样返回 nil, got %v", translated)
	}
	// unsupportedErr 是自动化中心返回的不支持触发类型错误。
	unsupportedErr := translateManualRuleError(automation.ErrManualRuleUnsupported)
	if !errors.Is(unsupportedErr, automationapp.ErrManualRuleUnsupported) || !errors.Is(unsupportedErr, automation.ErrManualRuleUnsupported) {
		t.Fatalf("不支持类型错误必须同时可判定应用层与原错误, got %v", unsupportedErr)
	}
	// activeErr 是自动化中心返回的重复触发错误。
	activeErr := translateManualRuleError(automation.ErrManualRuleActive)
	if !errors.Is(activeErr, automationapp.ErrManualRuleActive) || !errors.Is(activeErr, automation.ErrManualRuleActive) {
		t.Fatalf("重复触发错误必须同时可判定应用层与原错误, got %v", activeErr)
	}
	// otherErr 是其他执行失败原因，必须原样透传，避免被误判为可重试冲突。
	otherErr := fmt.Errorf("发送卡密失败")
	// translated 是其他错误的转换结果，必须仍可判定为原始错误。
	if translated := translateManualRuleError(otherErr); !errors.Is(translated, otherErr) {
		t.Fatalf("其他错误应原样透传, got %v", translated)
	}
}

// TestRunManualRuleRequiresDependencies 覆盖适配器缺少 Store 或自动化中心时的装配错误。
func TestRunManualRuleRequiresDependencies(t *testing.T) {
	// store、cleanup 分别是仅用于构造空适配器的测试数据库和释放函数。
	store, cleanup := newAdapterTestStore(t)
	defer cleanup()
	// ctx 是本次测试共用的数据库上下文。
	ctx := context.Background()
	// admin、adminErr 保存测试管理员账号及查询失败原因。
	admin, adminErr := store.Users.GetByUsername(ctx, "admin")
	if adminErr != nil || admin == nil {
		t.Fatalf("读取测试管理员失败: %v", adminErr)
	}
	// orderErr 表示测试订单写入结果，缺少自动化中心的场景必须先通过归属校验。
	if orderErr := store.Orders.Upsert(ctx, "order-1", db.OrderUpsertOpts{ItemID: "item-1", BuyerID: "buyer-1", CookieID: "cid", OrderStatus: "completed", Quantity: "1", Amount: "10.00"}); orderErr != nil {
		t.Fatalf("创建测试订单失败: %v", orderErr)
	}
	// ruleID 是同账号的允许触发类型规则，用于验证执行依赖缺失分支。
	ruleID := manualRunTestRule(t, store, admin.ID, "cid", "buyer_reviewed")
	// cases 保存缺少必需依赖的适配器实例及说明。
	cases := []struct {
		// name 是失败输出使用的场景名称。
		name string
		// repository 是当前待验证的适配器实例。
		repository *AutomationManualRunRepository
		// ruleID 是当前场景提交的规则标识。
		ruleID int64
	}{
		{name: "空适配器", repository: nil, ruleID: ruleID},
		{name: "缺少 Store", repository: NewAutomationManualRunRepository(nil, automation.New(store, nil, nil)), ruleID: ruleID},
		{name: "缺少自动化中心", repository: NewAutomationManualRunRepository(store, nil), ruleID: ruleID},
		{name: "规则不存在", repository: NewAutomationManualRunRepository(store, nil), ruleID: ruleID + 1000},
	}
	// testCase 是当前待验证装配场景，循环内直接使用每轮独立变量。
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			// sent、err 保存装配错误场景的返回值，必须失败且不产生发送数量。
			sent, err := testCase.repository.RunManualRule(ctx, admin.ID, testCase.ruleID, "order-1")
			if err == nil || sent != 0 {
				t.Fatalf("缺少依赖或归属失败时必须返回错误, got sent=%d err=%v", sent, err)
			}
		})
	}
}

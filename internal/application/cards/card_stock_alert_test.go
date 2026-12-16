package cards

import (
	"context"
	"errors"
	"testing"
)

// intPointer 返回整数指针，供卡密阈值草稿测试显式提交或清空阈值。
func intPointer(value int) *int {
	return &value
}

// TestServiceStockAlertThresholdCreateAndUpdate 验证库存告急阈值在创建、更新、省略保留和负数拒绝分支上的行为。
func TestServiceStockAlertThresholdCreateAndUpdate(t *testing.T) {
	// ctx 保存用例调用使用的非取消上下文。
	ctx := context.Background()
	// repository 保存记录创建与更新输入的持久化替身。
	repository := &cardRepositoryStub{createdID: 19, card: Card{ID: 3, UserID: 7, Name: "数据组", Type: "data", DataContent: "K1\nK2", StockAlertThreshold: 7}}
	// service 是绑定替身仓储的卡券应用服务。
	service := NewService(repository)
	// 创建时显式提交阈值应写入模型。
	if _, err := service.Create(ctx, 7, Draft{Name: "新组", Type: "text", TextContent: "内容", StockAlertThreshold: intPointer(5)}); err != nil {
		t.Fatalf("创建带阈值卡密组失败: %v", err)
	}
	if repository.createdCard.StockAlertThreshold != 5 {
		t.Fatalf("创建阈值未写入模型: %+v", repository.createdCard)
	}
	// 创建时省略阈值默认 0 表示关闭提醒。
	if _, err := service.Create(ctx, 7, Draft{Name: "新组2", Type: "text", TextContent: "内容"}); err != nil {
		t.Fatalf("创建省略阈值卡密组失败: %v", err)
	}
	if repository.createdCard.StockAlertThreshold != 0 {
		t.Fatalf("创建省略阈值应为 0: %+v", repository.createdCard)
	}
	// 创建时负数阈值应被拒绝。
	// validationErr 保存负数阈值创建返回的校验错误。
	var validationErr *ValidationError
	// err 保存负数阈值创建用例返回的校验错误；测试断言其可被解析为校验错误类型。
	if _, err := service.Create(ctx, 7, Draft{Name: "坏组", Type: "text", TextContent: "内容", StockAlertThreshold: intPointer(-1)}); !errors.As(err, &validationErr) {
		t.Fatalf("负数阈值创建应返回校验错误，got %v", err)
	}
	// 更新数据卡元数据时省略阈值保留旧值。
	if err := service.Update(ctx, 7, 3, Draft{Name: "数据组改名", Type: "data", Description: "说明"}); err != nil {
		t.Fatalf("更新数据卡元数据失败: %v", err)
	}
	if repository.updatedCard.StockAlertThreshold != 7 {
		t.Fatalf("省略阈值应保留旧值: %+v", repository.updatedCard)
	}
	// 更新数据卡元数据时显式 0 可关闭提醒。
	if err := service.Update(ctx, 7, 3, Draft{Name: "数据组改名", Type: "data", StockAlertThreshold: intPointer(0)}); err != nil {
		t.Fatalf("关闭数据卡阈值失败: %v", err)
	}
	if repository.updatedCard.StockAlertThreshold != 0 {
		t.Fatalf("显式 0 应关闭阈值: %+v", repository.updatedCard)
	}
	// 元数据更新路径同样拒绝负数阈值。
	if err := service.Update(ctx, 7, 3, Draft{Name: "数据组改名", Type: "data", StockAlertThreshold: intPointer(-2)}); !errors.As(err, &validationErr) {
		t.Fatalf("元数据更新负数阈值应返回校验错误，got %v", err)
	}
	// 整体更新路径：显式提交库存正文时阈值写入模型。
	if err := service.Update(ctx, 7, 3, Draft{Name: "数据组", Type: "data", DataContent: "K1", DataContentSet: true, StockAlertThreshold: intPointer(9)}); err != nil {
		t.Fatalf("整体更新数据卡失败: %v", err)
	}
	if repository.updatedCard.StockAlertThreshold != 9 {
		t.Fatalf("整体更新阈值未写入模型: %+v", repository.updatedCard)
	}
	// 整体更新路径同样拒绝负数阈值。
	if err := service.Update(ctx, 7, 3, Draft{Name: "数据组", Type: "data", DataContent: "K1", DataContentSet: true, StockAlertThreshold: intPointer(-3)}); !errors.As(err, &validationErr) {
		t.Fatalf("整体更新负数阈值应返回校验错误，got %v", err)
	}
}

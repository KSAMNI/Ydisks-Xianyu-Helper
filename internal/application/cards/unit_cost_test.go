package cards

import (
	"context"
	"testing"
)

// TestUnitCostPreservesAndValidates 验证创建分成本、更新省略保留、显式零清除与负数拒绝；成本不改变库存更新分支。
func TestUnitCostPreservesAndValidates(t *testing.T) {
	// repository 为记录成本写入与库存分支的本地替身；svc 是卡密应用服务。
	repository := &cardRepositoryStub{createdID: 9, card: Card{ID: 9, UserID: 7, Name: "数据", Type: "data", UnitCostCents: 125}}
	// svc 通过本地替身执行卡密成本用例，不进行外部调用。
	svc := NewService(repository)
	// cost 是合法分成本，draft 是用于新建的数据卡草稿。
	cost := int64(125)
	// draft 保存新建卡的明确成本与类型字段，库存内容不进入失败输出。
	draft := Draft{Name: "数据", Type: "data", DataContent: "test", Enabled: true, UnitCostCents: &cost}
	// err 保存创建或更新用例失败，不输出卡密内容。
	if _, err := svc.Create(context.Background(), 7, draft); err != nil {
		t.Fatal(err)
	}
	if repository.createdCard.UnitCostCents != 125 {
		t.Fatal("创建未保留整数分成本")
	}
	draft.UnitCostCents = nil
	draft.DataContentSet = false
	// err 保存仅改元数据时的更新错误。
	if err := svc.Update(context.Background(), 7, 9, draft); err != nil {
		t.Fatal(err)
	}
	if repository.updatedCard.UnitCostCents != 125 {
		t.Fatal("省略成本不得重置历史配置")
	}
	cost = 0
	draft.UnitCostCents = &cost
	// err 保存显式清零时的更新错误。
	if err := svc.Update(context.Background(), 7, 9, draft); err != nil {
		t.Fatal(err)
	}
	if repository.updatedCard.UnitCostCents != 0 {
		t.Fatal("显式零成本应可保存")
	}
	cost = -1
	// err 保存元数据分支拒绝负成本的结果。
	if err := svc.Update(context.Background(), 7, 9, draft); err == nil {
		t.Fatal("更新必须拒绝负成本")
	}
	// err 保存创建分支拒绝负成本的结果。
	if _, err := svc.Create(context.Background(), 7, draft); err == nil {
		t.Fatal("创建必须拒绝负成本")
	}
}

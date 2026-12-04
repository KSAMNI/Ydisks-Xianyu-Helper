package db

import (
	"context"
	"testing"
)

// TestAutomationActionSingleGiftPerOrderRoundTrip 验证“评价赠品多件只发一份”开关按动作持久化，未开启时默认关闭。
func TestAutomationActionSingleGiftPerOrderRoundTrip(t *testing.T) {
	// s、cleanup 保存本次持久化测试使用的数据库和清理函数。
	s, cleanup := newTestDB(t)
	defer cleanup()
	// ctx 控制本次测试的数据库读写取消。
	ctx := context.Background()
	// uid、cid 分别是测试用户与账号标识。
	uid, cid := seedAccount(t, s)
	// cardID 保存赠品动作引用的文本卡密组。
	cardID, _ := s.Cards.Create(ctx, &CardFull{Name: "赠品", Type: "text", TextContent: "G", Enabled: true, UserID: uid})
	// ruleID、err 保存新建规则标识与创建错误。
	ruleID, err := s.Automation.Create(ctx, makeAutomationRule(cid, uid, "i-gift", "buyer_reviewed", true, 100,
		AutomationActionInput{ActionType: "send_card", CardID: cardID, DeliveryCount: 1, SingleGiftPerOrder: true, Enabled: true, SortOrder: 1},
		AutomationActionInput{ActionType: "send_text", MessageTemplate: "谢谢", Enabled: true, SortOrder: 2},
	))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	// actions、readErr 保存回读的动作列表与读取错误。
	actions, readErr := s.Automation.Actions(ctx, ruleID)
	if readErr != nil || len(actions) != 2 {
		t.Fatalf("Actions len=%d err=%v", len(actions), readErr)
	}
	if !actions[0].SingleGiftPerOrder {
		t.Fatalf("开启的开关未持久化: %#v", actions[0])
	}
	if actions[1].SingleGiftPerOrder {
		t.Fatalf("未开启的动作默认必须关闭: %#v", actions[1])
	}
	// 更新后重新写回关闭状态也必须生效，避免开关无法关闭。
	if updateErr := s.Automation.Update(ctx, uid, ruleID, makeAutomationRule(cid, uid, "i-gift", "buyer_reviewed", true, 100,
		AutomationActionInput{ActionType: "send_card", CardID: cardID, DeliveryCount: 1, SingleGiftPerOrder: false, Enabled: true, SortOrder: 1},
	)); updateErr != nil {
		t.Fatalf("Update: %v", updateErr)
	}
	actions, readErr = s.Automation.Actions(ctx, ruleID)
	if readErr != nil || len(actions) != 1 || actions[0].SingleGiftPerOrder {
		t.Fatalf("关闭的开关未持久化: actions=%#v err=%v", actions, readErr)
	}
}

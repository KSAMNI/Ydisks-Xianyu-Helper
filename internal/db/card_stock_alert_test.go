package db

import (
	"context"
	"errors"
	"testing"
)

// TestEvaluateStockAlertLifecycle 验证库存告急评估在跌破阈值时只提醒一次、补货后重新武装，并在下一次跌破时产生新的告警序号。
func TestEvaluateStockAlertLifecycle(t *testing.T) {
	// store、cleanup 保存临时 SQLite Store 及测试完成时关闭连接池的函数。
	store, cleanup := newTestDB(t)
	defer cleanup()
	// ctx 保存卡密组写入与评估共用的取消上下文。
	ctx := context.Background()
	// createUserOK、createUserErr 保存创建测试用户的结果。
	createUserOK, createUserErr := store.Users.Create(ctx, "stock-alert-user", "stock-alert@example.com", "password")
	if createUserErr != nil || !createUserOK {
		t.Fatalf("创建库存告急测试用户失败: ok=%v err=%v", createUserOK, createUserErr)
	}
	// user、userErr 保存新增用户，用于建立卡密组所有权。
	user, userErr := store.Users.GetByUsername(ctx, "stock-alert-user")
	if userErr != nil {
		t.Fatalf("读取库存告急测试用户失败: %v", userErr)
	}
	// cardID、cardErr 保存带告急阈值的数据卡密组创建结果。
	cardID, cardErr := store.Cards.Create(ctx, &CardFull{Name: "告急组", Type: "data", DataContent: "K1\nK2\nK3\nK4\nK5", Enabled: true, UserID: user.ID, StockAlertThreshold: 3})
	if cardErr != nil || cardID <= 0 {
		t.Fatalf("创建数据卡密组失败: id=%d err=%v", cardID, cardErr)
	}
	// alert、alertErr 保存剩余 5 条（不低于阈值 3）时的评估结果。
	alert, alertErr := store.Cards.EvaluateStockAlert(ctx, cardID)
	if alertErr != nil {
		t.Fatalf("评估库存告急失败: %v", alertErr)
	}
	if alert.Alerted || alert.Remaining != 5 || alert.Threshold != 3 || alert.CardName != "告急组" {
		t.Fatalf("库存充足时评估结果异常: %+v", alert)
	}
	// 剩余 3 条等于阈值时仍视为未跌破，不发送告急。
	if _, updateErr := store.DB.ExecContext(ctx, `UPDATE cards SET data_content=? WHERE id=?`, "K1\nK2\nK3", cardID); updateErr != nil {
		t.Fatalf("更新库存失败: %v", updateErr)
	}
	alert, alertErr = store.Cards.EvaluateStockAlert(ctx, cardID)
	if alertErr != nil || alert.Alerted || alert.Remaining != 3 {
		t.Fatalf("等于阈值时不应告急: alert=%+v err=%v", alert, alertErr)
	}
	// 剩余 2 条低于阈值 3 时首次进入告急状态。
	if _, updateErr := store.DB.ExecContext(ctx, `UPDATE cards SET data_content=? WHERE id=?`, "K1\nK2", cardID); updateErr != nil {
		t.Fatalf("更新库存失败: %v", updateErr)
	}
	alert, alertErr = store.Cards.EvaluateStockAlert(ctx, cardID)
	if alertErr != nil || !alert.Alerted || alert.Remaining != 2 || alert.Sequence != 1 {
		t.Fatalf("首次跌破阈值应告急: alert=%+v err=%v", alert, alertErr)
	}
	// 同一轮告急重复评估不得再次提醒。
	alert, alertErr = store.Cards.EvaluateStockAlert(ctx, cardID)
	if alertErr != nil || alert.Alerted {
		t.Fatalf("同一轮告急不应重复提醒: alert=%+v err=%v", alert, alertErr)
	}
	// 补货回到阈值以上后重新武装。
	if _, updateErr := store.DB.ExecContext(ctx, `UPDATE cards SET data_content=? WHERE id=?`, "K1\nK2\nK3\nK4", cardID); updateErr != nil {
		t.Fatalf("补货失败: %v", updateErr)
	}
	alert, alertErr = store.Cards.EvaluateStockAlert(ctx, cardID)
	if alertErr != nil || alert.Alerted || alert.Remaining != 4 {
		t.Fatalf("补货后应重新武装: alert=%+v err=%v", alert, alertErr)
	}
	// 再次跌破阈值时产生第二个告警序号，保证新通知拥有不同的幂等键。
	if _, updateErr := store.DB.ExecContext(ctx, `UPDATE cards SET data_content=? WHERE id=?`, "K1", cardID); updateErr != nil {
		t.Fatalf("再次消耗库存失败: %v", updateErr)
	}
	alert, alertErr = store.Cards.EvaluateStockAlert(ctx, cardID)
	if alertErr != nil || !alert.Alerted || alert.Sequence != 2 {
		t.Fatalf("重新跌破阈值应产生新告警: alert=%+v err=%v", alert, alertErr)
	}
	// 删除卡密组时同步清理告急状态行。
	if deleteErr := store.Cards.Delete(ctx, cardID); deleteErr != nil {
		t.Fatalf("删除卡密组失败: %v", deleteErr)
	}
	// stateCount 保存删除后残留的告急状态行数量。
	var stateCount int
	// countErr 保存查询删除后残留告急状态行数量时的数据库错误。
	if countErr := store.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM card_stock_alerts WHERE card_id=?`, cardID).Scan(&stateCount); countErr != nil {
		t.Fatalf("查询告急状态失败: %v", countErr)
	}
	if stateCount != 0 {
		t.Fatalf("删除卡密组后应清理告急状态，got %d", stateCount)
	}
}

// TestEvaluateStockAlertSkipsDisabledAndNonDataCards 验证关闭阈值、非 data 类型与不存在的卡密组都不会触发告急。
func TestEvaluateStockAlertSkipsDisabledAndNonDataCards(t *testing.T) {
	// store、cleanup 保存临时 SQLite Store 及测试完成时关闭连接池的函数。
	store, cleanup := newTestDB(t)
	defer cleanup()
	// ctx 保存卡密组写入与评估共用的取消上下文。
	ctx := context.Background()
	// createUserOK、createUserErr 保存创建测试用户的结果。
	createUserOK, createUserErr := store.Users.Create(ctx, "stock-alert-skip", "stock-alert-skip@example.com", "password")
	if createUserErr != nil || !createUserOK {
		t.Fatalf("创建测试用户失败: ok=%v err=%v", createUserOK, createUserErr)
	}
	// user、userErr 保存新增用户，用于建立卡密组所有权。
	user, userErr := store.Users.GetByUsername(ctx, "stock-alert-skip")
	if userErr != nil {
		t.Fatalf("读取测试用户失败: %v", userErr)
	}
	// disabledID、disabledErr 保存阈值为 0 的数据卡密组创建结果。
	disabledID, disabledErr := store.Cards.Create(ctx, &CardFull{Name: "未启用告急", Type: "data", DataContent: "K1", Enabled: true, UserID: user.ID})
	if disabledErr != nil {
		t.Fatalf("创建数据卡密组失败: %v", disabledErr)
	}
	// alert、alertErr 保存阈值为 0 时的评估结果。
	alert, alertErr := store.Cards.EvaluateStockAlert(ctx, disabledID)
	if alertErr != nil || alert.Alerted || alert.Remaining != 0 || alert.Threshold != 0 {
		t.Fatalf("阈值 0 不应告急: alert=%+v err=%v", alert, alertErr)
	}
	// textID、textErr 保存带阈值但类型为 text 的卡密组创建结果。
	textID, textErr := store.Cards.Create(ctx, &CardFull{Name: "文本组", Type: "text", TextContent: "TEXT", Enabled: true, UserID: user.ID, StockAlertThreshold: 5})
	if textErr != nil {
		t.Fatalf("创建文本卡密组失败: %v", textErr)
	}
	alert, alertErr = store.Cards.EvaluateStockAlert(ctx, textID)
	if alertErr != nil || alert.Alerted {
		t.Fatalf("非 data 卡密组不应告急: alert=%+v err=%v", alert, alertErr)
	}
	// _, missingErr 保存不存在卡密组的评估错误。
	if _, missingErr := store.Cards.EvaluateStockAlert(ctx, 999999); !errors.Is(missingErr, ErrNotFound) {
		t.Fatalf("不存在的卡密组应返回 ErrNotFound，got %v", missingErr)
	}
	// nilStore 保存未初始化数据库连接的卡密仓储。
	nilStore := &Cards{}
	// initErr 保存未初始化数据库连接的仓储调用返回的错误；此处断言其必须非空。
	if _, initErr := nilStore.EvaluateStockAlert(ctx, 1); initErr == nil {
		t.Fatal("未初始化的卡密仓储应返回错误")
	}
}

// TestCountCardStockLinesIgnoresBlankLines 验证库存行数统计兼容 CRLF 并忽略空行。
func TestCountCardStockLinesIgnoresBlankLines(t *testing.T) {
	// cases 保存库存正文样例与期望非空行数。
	cases := []struct {
		// name 是子用例说明。
		name string
		// content 是待统计的库存正文。
		content string
		// want 是期望的非空行数。
		want int64
	}{
		{name: "空正文", content: "", want: 0},
		{name: "CRLF 与空行", content: "K1\r\n\r\n K2 \n", want: 2},
		{name: "纯空白行", content: " \n\t\n", want: 0},
	}
	// testCase 是当前遍历的库存正文样例，包含说明、正文与期望非空行数。
	for _, testCase := range cases {
		// got 保存当前样例统计出的非空卡密行数，用于与期望值比对。
		if got := countCardStockLines(testCase.content); got != testCase.want {
			t.Fatalf("%s: got=%d want=%d", testCase.name, got, testCase.want)
		}
	}
}

package automation

import "testing"

// TestExtractTaskFromWS_ReviewClassification 验证四类评价卡片按“谁完成了评价”分别处理。
// 只有买家完成评价（阶段码 10）与双方互评完成（阶段码 12）进入赠品分支；
// 买家确认收货卡片（阶段码 20 或“确认收货带评价_卖家”任务名）只推进订单完成，本账号评价买家不得触发。
func TestExtractTaskFromWS_ReviewClassification(t *testing.T) {
	// cases 覆盖真实线上出现的评价业务键与期望触发结果。
	cases := []struct {
		// name 是场景名称。
		name string
		// raw 是解密后的平台报文。
		raw string
		// wantTrigger 是期望触发类型；空字符串表示不产生任务。
		wantTrigger string
		// wantStatus 是期望携带的订单状态；空字符串表示不携带。
		wantStatus string
	}{
		{
			name: "买家评价卖家触发赠品",
			raw: `{"1":{"2":"62904549781@goofish","10":{"reminderContent":"[我完成了评价]",
			  "reminderUrl":"fleamarket://message_chat?itemId=1063217820795&sid=62904549781",
			  "extJson":"{\"updateKey\":\"62904549781:3310145690545023994:10:BUYER_RATE_SELLER:26\",\"contentType\":\"26\"}"}}}`,
			wantTrigger: TriggerBuyerReviewed,
		},
		{
			name: "双方互评完成触发赠品",
			raw: `{"1":{"2":"68184570992@goofish","10":{"reminderContent":"[我完成了评价]",
			  "reminderUrl":"fleamarket://message_chat?itemId=1088769504041&sid=68184570992",
			  "extJson":"{\"updateKey\":\"68184570992:5127893784039037547:12:BUYER_RATE_DONE_SELLER:26\",\"contentType\":\"26\"}"}}}`,
			wantTrigger: TriggerBuyerReviewed,
		},
		{
			name: "确认收货卡片只推进订单完成不触发赠品",
			raw: `{"1":{"2":"62904549781@goofish","7":1,"10":{"reminderContent":"快给ta一个评价吧～",
			  "reminderTitle":"买家已确认收货","senderUserId":"buyer-4",
			  "reminderUrl":"fleamarket://order_detail?id=3310145690545023995&role=seller&sid=62904549781",
			  "bizTag":"{\"taskName\":\"确认收货带评价_卖家\"}",
			  "extJson":"{\"updateKey\":\"3310145690545023995:20:BUYER_CONFIRM_RATE_SELLER:74\",\"contentType\":\"25\"}"}}}`,
			wantTrigger: TriggerOrderCompleted,
			wantStatus:  "completed",
		},
		{
			name: "缺少业务键时由确认收货任务名兜底为订单完成",
			raw: `{"1":{"2":"62904549781@goofish","7":1,"10":{"reminderContent":"快给ta一个评价吧～",
			  "reminderTitle":"买家已确认收货","senderUserId":"buyer-4",
			  "reminderUrl":"fleamarket://order_detail?id=3310145690545023995&role=seller&sid=62904549781",
			  "bizTag":"{\"taskName\":\"确认收货带评价_卖家\"}"}}}`,
			wantTrigger: TriggerOrderCompleted,
			wantStatus:  "completed",
		},
		{
			name: "本账号评价买家不得触发赠品",
			raw: `{"1":{"2":"68785398580@goofish","10":{"bizTag":"{\"taskName\":\"期待评价_卖家\"}",
			  "detailNotice":"[我完成了评价]","reminderContent":"[我完成了评价]","redReminder":"交易成功",
			  "reminderUrl":"fleamarket://message_chat?itemId=1088769504041&sid=68785398580",
			  "extJson":"{\"updateKey\":\"68785398580:5127465711018019837:11:SELLER_RATE_SELLER:26\",\"contentType\":\"26\"}"}}}`,
			wantTrigger: "",
		},
		{
			name: "业务键缺失且任务名无法区分方向时不触发",
			raw: `{"1":{"2":"62904549781@goofish","10":{"bizTag":"{\"taskName\":\"期待评价_卖家\"}",
			  "reminderContent":"[我完成了评价]",
			  "reminderUrl":"fleamarket://message_chat?itemId=1063217820795&sid=62904549781"}}}`,
			wantTrigger: "",
		},
	}
	// testCase 是当前待验证的评价卡片样本。
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			// raw 是当前样本的解密报文。
			raw := mustMap(t, testCase.raw)
			// task 是统一入口解析出的自动化任务。
			task := ExtractTaskFromWS("acc1", "cookie", raw)
			// got 是实际触发类型，未生成任务时为空。
			got := ""
			if task != nil {
				got = task.TriggerType
			}
			if got != testCase.wantTrigger {
				t.Fatalf("trigger=%q want %q task=%+v", got, testCase.wantTrigger, task)
			}
			if task != nil && task.OrderStatus != testCase.wantStatus {
				t.Fatalf("order_status=%q want %q", task.OrderStatus, testCase.wantStatus)
			}
		})
	}
}

// TestClassifyReviewCardReportsActor 验证引擎可直接取到“谁完成了评价”，用于聊天卡片展示与事实记录。
func TestClassifyReviewCardReportsActor(t *testing.T) {
	// cases 覆盖四种评价方与阶段码。
	cases := []struct {
		// name 是场景名称。
		name string
		// raw 是解密后的平台报文。
		raw string
		// wantActor 是期望完成评价的一方。
		wantActor string
		// wantCode 是期望阶段码。
		wantCode string
	}{
		{
			name: "买家评价",
			raw: `{"1":{"2":"62904549781@goofish","10":{"reminderContent":"[我完成了评价]",
			  "extJson":"{\"updateKey\":\"62904549781:3310145690545023994:10:BUYER_RATE_SELLER:26\"}"}}}`,
			wantActor: "buyer", wantCode: "10",
		},
		{
			name: "卖家评价",
			raw: `{"1":{"2":"68785398580@goofish","10":{"reminderContent":"[我完成了评价]",
			  "extJson":"{\"updateKey\":\"68785398580:5127465711018019837:11:SELLER_RATE_SELLER:26\"}"}}}`,
			wantActor: "seller", wantCode: "11",
		},
		{
			name: "双方互评",
			raw: `{"1":{"2":"68184570992@goofish","10":{"reminderContent":"[我完成了评价]",
			  "extJson":"{\"updateKey\":\"68184570992:5127893784039037547:12:BUYER_RATE_DONE_SELLER:26\"}"}}}`,
			wantActor: "both", wantCode: "12",
		},
		{
			name: "买家确认收货",
			raw: `{"1":{"2":"62904549781@goofish","10":{"reminderContent":"快给ta一个评价吧～",
			  "extJson":"{\"updateKey\":\"3310145690545023995:20:BUYER_CONFIRM_RATE_SELLER:74\"}"}}}`,
			wantActor: "", wantCode: "20",
		},
	}
	// testCase 是当前待验证的分类样本。
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			// stage 是分类器给出的评价分类结果。
			stage := ClassifyReviewCard(mustMap(t, testCase.raw))
			if !stage.IsReview || string(stage.Actor) != testCase.wantActor || stage.Code != testCase.wantCode {
				t.Fatalf("分类结果错误: %+v", stage)
			}
		})
	}
}

package reviewcard

import (
	"testing"
)

// TestClassifyBusinessKeys 验证五类平台评价业务键都能被准确归类到完成评价的一方。
// 评价方向只由业务键决定，同一句“[我完成了评价]”文案在不同业务键下语义完全不同。
func TestClassifyBusinessKeys(t *testing.T) {
	// cases 覆盖真实线上出现的评价业务键及其期望评价方。
	cases := []struct {
		// name 是场景名称，便于定位失败样本。
		name string
		// key 是平台 updateKey。
		key string
		// actor 是期望的完成评价方。
		actor Actor
		// code 是期望解析出的平台阶段码。
		code string
		// confirm 表示该卡片是否同时代表确认收货。
		confirm bool
	}{
		{name: "买家评价卖家", key: "62904549781:3310145690545023994:10:BUYER_RATE_SELLER:26", actor: ActorBuyer, code: "10"},
		{name: "卖家评价买家", key: "68785398580:5127465711018019837:11:SELLER_RATE_SELLER:26", actor: ActorSeller, code: "11"},
		{name: "双方互评完成", key: "68184570992:5127893784039037547:12:BUYER_RATE_DONE_SELLER:26", actor: ActorBoth, code: "12"},
		{name: "买家确认收货", key: "3310145690545023995:20:BUYER_CONFIRM_RATE_SELLER:74", actor: ActorUnknown, code: "20", confirm: true},
		{name: "买家侧副本", key: "68785398580:5127465711018019837:11:SELLER_RATE_BUYER:26", actor: ActorSeller, code: "11"},
		{name: "小写业务键", key: "62904549781:3310145690545023994:10:buyer_rate_seller:26", actor: ActorBuyer, code: "10"},
	}
	// testCase 是当前待验证的业务键样本。
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			// stage 是当前业务键的分类结果。
			stage := Classify(testCase.key, "")
			if !stage.IsReview || stage.Actor != testCase.actor || stage.Code != testCase.code || stage.ConfirmWithReceipt != testCase.confirm {
				t.Fatalf("分类结果错误: %+v", stage)
			}
		})
	}
}

// TestClassifyTaskNameFallback 验证业务键缺失时由平台任务名兜底，且不把方向不明的任务名当成买家评价。
// “确认收货带评价_卖家”只证明买家确认收货：线上买家未提交评价时同样会出现，必须保持方向未知。
func TestClassifyTaskNameFallback(t *testing.T) {
	// cases 覆盖任务名兜底与无法区分方向的场景。
	cases := []struct {
		// name 是场景名称。
		name string
		// taskName 是平台 bizTag 任务名。
		taskName string
		// actor 是期望评价方。
		actor Actor
		// isReview 表示是否应识别为评价卡片。
		isReview bool
	}{
		{name: "确认收货带评价任务名只证明收货", taskName: "确认收货带评价_卖家", actor: ActorUnknown, isReview: true},
		{name: "完成互评任务名", taskName: "完成互评_卖家", actor: ActorBoth, isReview: true},
		{name: "期待评价无法区分方向", taskName: "期待评价_卖家", actor: ActorUnknown, isReview: true},
		{name: "付款任务名不是评价", taskName: "付款完成待发货_卖家", isReview: false},
		{name: "空任务名不是评价", taskName: "", isReview: false},
	}
	// testCase 是当前待验证的任务名样本。
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			// stage 是当前任务名的分类结果。
			stage := Classify("", testCase.taskName)
			if stage.IsReview != testCase.isReview || stage.Actor != testCase.actor {
				t.Fatalf("分类结果错误: %+v", stage)
			}
		})
	}
}

// TestTriggersBuyerGift 验证只有买家完成评价（含互评完成）才允许触发评价赠品。
// 买家确认收货卡片的评价方未知，因此不得触发赠品。
func TestTriggersBuyerGift(t *testing.T) {
	// cases 覆盖四种评价方与赠品触发关系。
	cases := []struct {
		// actor 是完成评价的一方。
		actor Actor
		// isReview 表示是否为评价卡片。
		isReview bool
		// want 是期望是否触发赠品。
		want bool
	}{
		{actor: ActorBuyer, isReview: true, want: true},
		{actor: ActorBoth, isReview: true, want: true},
		{actor: ActorSeller, isReview: true, want: false},
		{actor: ActorUnknown, isReview: true, want: false},
		{actor: ActorBuyer, isReview: false, want: false},
	}
	// testCase 是当前待验证的评价方样本。
	for _, testCase := range cases {
		// stage 是只用于触发判定的分类结果。
		stage := Stage{Actor: testCase.actor, IsReview: testCase.isReview}
		// got 是当前评价方是否触发赠品的判定结果。
		if got := stage.TriggersBuyerGift(); got != testCase.want {
			t.Fatalf("actor=%q isReview=%v got=%v want=%v", testCase.actor, testCase.isReview, got, testCase.want)
		}
	}
}

// TestFromRawLiveEnvelope 验证实时信封里 extJson 是字符串时仍能取到业务键与阶段码。
func TestFromRawLiveEnvelope(t *testing.T) {
	// raw 是真实 stage10 评价卡片形状的实时报文。
	raw := map[string]any{
		"1": map[string]any{
			"2": "62904549781@goofish",
			"10": map[string]any{
				"reminderContent": "[我完成了评价]",
				"reminderUrl":     "fleamarket://message_chat?itemId=1063217820795&sid=62904549781",
				"extJson":         `{"updateKey":"62904549781:3310145690545023994:10:BUYER_RATE_SELLER:26","contentType":"26"}`,
			},
		},
	}
	// stage 是解析出的评价分类。
	stage := FromRaw(raw)
	if !stage.IsReview || stage.Actor != ActorBuyer || stage.Code != "10" || stage.Key != keyBuyerRate {
		t.Fatalf("实时信封分类错误: %+v", stage)
	}
}

// TestFromRawHistoryContent 验证历史卡片 JSON 里的内嵌对象同样可解析，且非评价报文不被误判。
func TestFromRawHistoryContent(t *testing.T) {
	// raw 模拟历史同步解出的卡片载荷：业务键位于嵌套 extJson 对象中。
	raw := map[string]any{
		"contentType": "25",
		"extJson":     map[string]any{"updateKey": "3310145690545023995:20:BUYER_CONFIRM_RATE_SELLER:74"},
	}
	// stage 是历史载荷解析出的评价分类。
	stage := FromRaw(raw)
	if !stage.IsReview || stage.Actor != ActorUnknown || !stage.ConfirmWithReceipt || stage.Code != "20" {
		t.Fatalf("历史载荷分类错误: %+v", stage)
	}
	// other 是不含任何评价业务键的普通付款卡片，必须保持非评价。
	other := map[string]any{"extJson": `{"updateKey":"chat:order:10:TRADE_PAID_DONE_SELLER:26"}`}
	// got 是付款卡片经分类器解析后的结果，必须不是评价卡片。
	if got := FromRaw(other); got.IsReview {
		t.Fatalf("付款卡片被误判为评价卡片: %+v", got)
	}
}

// TestFromRawDepthLimit 验证异常深度的报文不会无限递归，且超过解析上限后不再识别业务键。
func TestFromRawDepthLimit(t *testing.T) {
	// nested 是从内向外构造的深层对象链；每层只增加一个字段，避免字符串重复转义造成指数增长。
	nested := map[string]any{"updateKey": "chat:order:12:BUYER_RATE_DONE_SELLER:26"}
	// depth 是当前构造层数；超过解析上限后业务键不应再被找到。
	for depth := 0; depth < 40; depth++ {
		nested = map[string]any{"payload": nested}
	}
	// stage 是深层报文的分类结果；深度超限时必须按非评价处理且不 panic。
	stage := FromRaw(nested)
	if stage.IsReview {
		t.Fatalf("超过解析深度的报文不应被识别为评价卡片: %+v", stage)
	}
	// shallow 是深度在限制内的同类报文，必须仍能识别出评价方。
	shallow := map[string]any{"payload": map[string]any{"updateKey": "chat:order:12:BUYER_RATE_DONE_SELLER:26"}}
	// got 是限制内报文解析出的分类结果，必须仍能证明双方已完成互评。
	if got := FromRaw(shallow); !got.IsReview || got.Actor != ActorBoth {
		t.Fatalf("限制内的报文应被识别: %+v", got)
	}
}

// TestConfirmReceiptCardDoesNotTriggerBuyerGift 回归验证买家确认收货卡片（阶段码 20）不触发评价赠品。
// 线上事实：买家仅确认收货、未提交评价时平台就会推送该卡片；赠品只能由阶段码 10/12 的卡片触发。
func TestConfirmReceiptCardDoesNotTriggerBuyerGift(t *testing.T) {
	// receipt 是用真实业务键分类出的买家确认收货卡片。
	receipt := Classify("3310145690545023995:20:BUYER_CONFIRM_RATE_SELLER:74", "")
	if !receipt.IsReview || !receipt.ConfirmWithReceipt {
		t.Fatalf("确认收货卡片必须被识别为确认收货类卡片: %+v", receipt)
	}
	if receipt.TriggersBuyerGift() {
		t.Fatalf("确认收货卡片不得触发评价赠品: %+v", receipt)
	}
	// taskFallback 是缺少业务键时由“确认收货带评价_卖家”任务名兜底得到的分类结果。
	taskFallback := Classify("", "确认收货带评价_卖家")
	if !taskFallback.IsReview || !taskFallback.ConfirmWithReceipt || taskFallback.TriggersBuyerGift() {
		t.Fatalf("确认收货任务名兜底不得触发评价赠品: %+v", taskFallback)
	}
	// rated 是买家真正完成评价的阶段码 10 卡片，必须触发赠品。
	rated := Classify("62904549781:3310145690545023994:10:BUYER_RATE_SELLER:26", "")
	if !rated.TriggersBuyerGift() {
		t.Fatalf("买家完成评价卡片必须触发评价赠品: %+v", rated)
	}
}

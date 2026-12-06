// Package reviewcard 统一解析闲鱼交易评价系统卡片，明确每张卡片是“谁完成了评价”。
//
// 边界：本包只做纯字符串与 JSON 分类，不读写数据库、不访问平台、不产生任何副作用。
// 平台至少存在四类评价业务键（阶段码 10/11/12/20），而展示文案几乎相同（多为“[我完成了评价]”），
// 因此评价方向必须由 updateKey 业务键决定，禁止用中文文案推断是谁评价了谁。
package reviewcard

import (
	"encoding/json"
	"sort"
	"strings"
)

// Actor 表示一张评价卡片中完成评价的一方。
type Actor string

const (
	// ActorUnknown 表示卡片没有可用于区分评价方的业务键。
	ActorUnknown Actor = ""
	// ActorBuyer 表示买家完成了对本账号（卖家）的评价。
	ActorBuyer Actor = "buyer"
	// ActorSeller 表示本账号（卖家）完成了对买家的评价，通常来自自动评价。
	ActorSeller Actor = "seller"
	// ActorBoth 表示买卖双方都已完成互评。
	ActorBoth Actor = "both"
)

// 平台评价业务键常量；匹配顺序按长度优先，避免长键被短键包含关系误判。
const (
	// keyBuyerConfirm 是买家确认收货卡片的业务键（阶段码 20，contentType 25）。
	// 线上事实：买家仅确认收货、尚未提交评价时平台就推送该卡片（文案“快给ta一个评价吧～”），
	// 买家真正完成评价后平台另发阶段码 10 的 BUYER_RATE_SELLER，因此它不能证明买家已评价。
	keyBuyerConfirm = "BUYER_CONFIRM_RATE_SELLER"
	// keyBuyerDone 是双方完成互评的业务键（阶段码 12）。
	keyBuyerDone = "BUYER_RATE_DONE_SELLER"
	// keyBuyerRate 是买家评价卖家的业务键（阶段码 10）。
	keyBuyerRate = "BUYER_RATE_SELLER"
	// keySellerRate 是本账号评价买家的业务键（阶段码 11）。
	keySellerRate = "SELLER_RATE_SELLER"
	// keySellerBuyer 是卖家评价买家的买家侧副本业务键；出现在买家账号的会话中。
	keySellerBuyer = "SELLER_RATE_BUYER"
)

// stage 是评价卡片分类结果的内部构造器输入，避免调用方直接拼装不一致字段。
type stage struct {
	// key 是命中的平台业务键，未命中时为空。
	key string
	// code 是业务键前的平台阶段码，缺失时为空。
	code string
	// actor 是完成评价的一方。
	actor Actor
	// confirm 表示该卡片是否同时代表买家确认收货。
	confirm bool
	// isReview 表示该卡片是否可被证明为评价类卡片。
	isReview bool
}

// Stage 是一张评价卡片的分类结果，供自动化、聊天入库与前端展示共用。
type Stage struct {
	// Key 是命中的平台业务键；未命中时为空字符串。
	Key string
	// Code 是业务键前的平台阶段码（如 10、11、12、20）；无法解析时为空字符串。
	Code string
	// Actor 是完成评价的一方；无法区分时为 ActorUnknown。
	Actor Actor
	// ConfirmWithReceipt 表示该卡片是买家确认收货卡片；它只证明订单完成，不证明买家已完成评价。
	ConfirmWithReceipt bool
	// IsReview 表示该卡片确实是评价类卡片；false 时其它字段没有业务含义。
	IsReview bool
}

// Classify 按 updateKey 业务键与平台任务名分类一张评价卡片。
// updateKey 是平台扩展字段中的稳定业务键；taskName 是 bizTag 中的平台任务名，仅在业务键缺失时用于兜底。
// 返回值 IsReview 为 false 表示当前报文不是评价卡片，调用方不得据此记录评价事实。
func Classify(updateKey, taskName string) Stage {
	// upperKey 是统一大写后的业务键，避免平台大小写差异导致漏判。
	upperKey := strings.ToUpper(strings.TrimSpace(updateKey))
	// result 保存本次分类结果；业务键命中时直接返回，不再参考任务名。
	if result, ok := classifyByKey(upperKey); ok {
		return result
	}
	return classifyByTaskName(strings.TrimSpace(taskName))
}

// classifyByKey 按业务键分类；ok 为 false 表示业务键没有命中任何评价类型。
func classifyByKey(upperKey string) (Stage, bool) {
	// cases 按长度优先排列，保证“确认收货带评价”与“互评完成”先于“买家评价”匹配。
	cases := []struct {
		// key 是待匹配的平台业务键。
		key string
		// actor 是该业务键对应的评价方。
		actor Actor
		// confirm 表示该业务键是否同时代表确认收货。
		confirm bool
	}{
		{key: keyBuyerConfirm, actor: ActorUnknown, confirm: true},
		{key: keyBuyerDone, actor: ActorBoth},
		{key: keyBuyerRate, actor: ActorBuyer},
		{key: keySellerRate, actor: ActorSeller},
		{key: keySellerBuyer, actor: ActorSeller},
	}
	// candidate 是当前遍历的业务键候选。
	for _, candidate := range cases {
		if !strings.Contains(upperKey, candidate.key) {
			continue
		}
		return Stage{
			Key:                candidate.key,
			Code:               stageCode(upperKey, candidate.key),
			Actor:              candidate.actor,
			ConfirmWithReceipt: candidate.confirm,
			IsReview:           true,
		}, true
	}
	return Stage{}, false
}

// classifyByTaskName 在业务键缺失时用平台任务名兜底分类。
// 平台任务名形如“期待评价_卖家”“确认收货带评价_卖家”“完成互评_卖家”；
// 只识别明确的评价动作词，其它任务名一律视为非评价卡片。
func classifyByTaskName(taskName string) Stage {
	if taskName == "" {
		return Stage{}
	}
	// 互评完成优先于单方评价，避免“完成互评”被当成买家单方评价。
	if strings.Contains(taskName, "互评") {
		return Stage{Actor: ActorBoth, IsReview: true}
	}
	if strings.Contains(taskName, "评价") {
		// “确认收货带评价_卖家”是买家确认收货时推送的平台任务名，线上同样出现在买家未评价的订单上；
		// 它只能证明确认收货，无法证明评价方向，因此与其它方向不明的任务名一样保持 ActorUnknown。
		if strings.Contains(taskName, "确认收货") {
			return Stage{Actor: ActorUnknown, ConfirmWithReceipt: true, IsReview: true}
		}
		return Stage{Actor: ActorUnknown, IsReview: true}
	}
	return Stage{}
}

// stageCode 从 updateKey 中取出业务键前一段的平台阶段码。
// updateKey 有两种布局：「会话:订单:阶段码:业务键:序号」与「订单:阶段码:业务键:序号」，
// 业务键前一段即为阶段码；该段不是纯数字时返回空字符串。
func stageCode(upperKey, businessKey string) string {
	// parts 是按冒号切分的业务键片段。
	parts := strings.Split(upperKey, ":")
	// index 是业务键所在片段下标，未找到时为 -1。
	index := -1
	// part 是当前遍历的业务键片段。
	for position, part := range parts {
		if strings.Contains(part, businessKey) {
			index = position
			break
		}
	}
	if index <= 0 {
		return ""
	}
	// candidate 是业务键前一段文本，必须是纯数字才视为阶段码。
	candidate := strings.TrimSpace(parts[index-1])
	if candidate == "" {
		return ""
	}
	// character 是阶段码中的当前字符；非数字说明该段不是阶段码。
	for _, character := range candidate {
		if character < '0' || character > '9' {
			return ""
		}
	}
	return candidate
}

// TriggersBuyerGift 判断该评价卡片是否证明“买家已经完成评价”，从而应触发评价赠品。
// 只有买家本人完成评价（阶段码 10）与双方互评完成（阶段码 12）才成立；
// 买家确认收货卡片（阶段码 20）的评价方未知，本账号评价买家（自动评价）与买家侧副本都不得触发赠品。
func (s Stage) TriggersBuyerGift() bool {
	if !s.IsReview {
		return false
	}
	return s.Actor == ActorBuyer || s.Actor == ActorBoth
}

// fromRawMaxDepth 限制原始报文递归解析深度，避免异常报文占用无限栈空间。
const fromRawMaxDepth = 16

// FromRaw 从平台原始报文（实时信封或历史卡片 JSON）中提取评价分类。
// raw 可以是任意层级的对象、数组或内嵌 JSON 字符串；遍历顺序固定为字段名字典序，保证同一报文结果可复现。
// 返回值 IsReview 为 false 表示该报文不是评价卡片。
func FromRaw(raw map[string]any) Stage {
	// foundKey 是遍历中命中的第一个 updateKey 或包含业务键的字符串。
	var foundKey string
	// foundTaskName 是遍历中命中的第一个平台任务名。
	var foundTaskName string
	// walk 递归收集业务键与任务名，命中后不再覆盖已有值。
	var walk func(value any, depth int)
	walk = func(value any, depth int) {
		if depth > fromRawMaxDepth {
			return
		}
		switch // typed 是当前节点按运行时类型断言后的值。
		typed := value.(type) {
		case map[string]any:
			// keys 是按字典序排列的字段名，保证多候选时结果稳定。
			keys := make([]string, 0, len(typed))
			// key 是当前对象的字段名。
			for key := range typed {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			// key 是排序后的字段名。
			for _, key := range keys {
				// nested 是当前字段对应的待继续解析值。
				nested := typed[key]
				// normalizedKey 是忽略大小写与分隔符差异后的字段名。
				normalizedKey := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(key), "_", ""), "-", ""))
				switch normalizedKey {
				case "updatekey":
					if foundKey == "" {
						foundKey = strings.TrimSpace(stringOf(nested))
					}
				case "taskname":
					if foundTaskName == "" {
						foundTaskName = strings.TrimSpace(stringOf(nested))
					}
				}
				walk(nested, depth+1)
			}
		case []any:
			// nested 是数组中的当前节点。
			for _, nested := range typed {
				walk(nested, depth+1)
			}
		case string:
			// text 是去除两端空白后的字符串，可能是内嵌 JSON 或业务键本身。
			text := strings.TrimSpace(typed)
			if foundKey == "" && containsBusinessKey(text) {
				foundKey = text
			}
			if !strings.HasPrefix(text, "{") && !strings.HasPrefix(text, "[") {
				return
			}
			// nested 是内嵌 JSON 反序列化后的节点；解析失败说明该字符串不携带结构化事实。
			var nested any
			if json.Unmarshal([]byte(text), &nested) == nil {
				walk(nested, depth+1)
			}
		}
	}
	walk(raw, 0)
	return Classify(foundKey, foundTaskName)
}

// containsBusinessKey 判断文本是否包含任一评价业务键。
func containsBusinessKey(text string) bool {
	// upper 是统一大写后的待检查文本。
	upper := strings.ToUpper(text)
	// key 是当前遍历的评价业务键。
	for _, key := range []string{keyBuyerConfirm, keyBuyerDone, keyBuyerRate, keySellerRate, keySellerBuyer} {
		if strings.Contains(upper, key) {
			return true
		}
	}
	return false
}

// stringOf 把任意 JSON 标量转换为字符串；对象与数组返回空字符串，避免把结构体误当成业务键。
func stringOf(value any) string {
	switch // typed 是当前值按运行时类型断言后的结果。
	typed := value.(type) {
	case string:
		return typed
	case nil:
		return ""
	default:
		return ""
	}
}

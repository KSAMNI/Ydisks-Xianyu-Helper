package automation

import (
	"math"
	"strconv"
	"strings"
)

// nonNegativeReviewHours 校验 value 是显式非负整数小时数，返回整数及合法性；空字符串、缺省和分数均不冒充零。
// 兼容旧 JSON 数字和数字字符串，调用方只在合法时覆盖历史默认 72 小时。
func nonNegativeReviewHours(value any) (int, bool) {
	// hours 是通过数值类型或历史字符串归一化后的等待时间。
	var hours float64
	switch typed := value.(type) { // typed 是原始配置字段的实际类型。
	case float64:
		hours = typed
	case int:
		if typed < 0 {
			return 0, false
		}
		return typed, true
	case string:
		// text 保留编辑中的空值为非法值；parseErr 是严格数值解析错误。
		text := strings.TrimSpace(typed)
		if text == "" {
			return 0, false
		}
		// parsed 与 parseErr 是历史字符串小时数及解析失败。
		parsed, parseErr := strconv.ParseFloat(text, 64)
		if parseErr != nil {
			return 0, false
		}
		hours = parsed
	default:
		return 0, false
	}
	if math.IsNaN(hours) || math.IsInf(hours, 0) || hours < 0 || hours >= float64(int(^uint(0)>>1)) || math.Trunc(hours) != hours {
		return 0, false
	}
	return int(hours), true
}

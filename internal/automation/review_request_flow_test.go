package automation

import "testing"

// TestNonNegativeReviewHours 验证零小时与缺省、空草稿、负数和分数严格区分；t 只执行确定性配置解析。
func TestNonNegativeReviewHours(t *testing.T) {
	// value 是缺省、编辑中空值或非法小时配置，应保持历史默认值而非当作零。
	for _, value := range []any{nil, "", -1, 1.5, "-1", "1.5", true} {
		// hours 和 valid 是解析值及是否合法的结果。
		hours, valid := nonNegativeReviewHours(value)
		if valid {
			t.Fatalf("非法小时被接受: %v -> %d", value, hours)
		}
	}
	// value 是合法旧字符串或 JSON 数字，0 必须被接受并区别于未配置。
	for _, value := range []any{0, float64(0), "0", "24", 24, float64(72)} {
		// hours 和 valid 是归一化小时数及合法标志。
		hours, valid := nonNegativeReviewHours(value)
		if !valid || hours < 0 {
			t.Fatalf("合法小时被拒绝: %v", value)
		}
	}
}

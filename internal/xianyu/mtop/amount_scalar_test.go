package mtop

import (
	"encoding/json"
	"testing"
)

// TestMtopAmountScalarPreservesFraction 用 t 验证数值金额转文本不截断，全部测试均为纯解析。
func TestMtopAmountScalarPreservesFraction(t *testing.T) {
	// cases 列出 JSON 常见标量和整数兼容输入。
	cases := []struct {
		// value 是待转换平台值；want 是不丢小数的文本。
		value any
		want  string
	}{{92.5, "92.5"}, {12.99, "12.99"}, {0.1, "0.1"}, {12.0, "12"}, {json.Number("92.50"), "92.50"}, {"92.50", "92.50"}, {12, "12"}, {nil, ""}}
	// scenario 是一个纯标量转换场景。
	for _, scenario := range cases {
		// actual 是平台标量原样转换的文本。
		if actual := mtopString(scenario.value); actual != scenario.want {
			t.Fatalf("金额标量=%v 结果=%q want=%q", scenario.value, actual, scenario.want)
		}
	}
}

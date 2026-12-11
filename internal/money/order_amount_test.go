package money

import (
	"errors"
	"strings"
	"testing"
)

// TestOrderAmountCentsStrict 验证人民币符号、严格千分组、小数进位、单笔上限及超长输入，不涉及平台。
func TestOrderAmountCentsStrict(t *testing.T) {
	// cases 保存原始文本、期望整数分及稳定错误。
	cases := []struct {
		// raw 是待解析的元文本；want 是期望分；err 是格式或上限错误。
		raw  string
		want int64
		err  error
	}{
		{"￥1,234.56", 123456, nil}, {" ¥ 0.005 ", 1, nil}, {"0.0049", 0, nil}, {"92.5", 9250, nil}, {"000.01", 1, nil},
		{"10000000", MaxOrderAmountCents, nil}, {"10000000.000", MaxOrderAmountCents, nil}, {"9999999.999", MaxOrderAmountCents, nil},
		{"10000000.001", 0, ErrAmountOutOfRange}, {strings.Repeat("9", 400), 0, ErrAmountOutOfRange},
		{"1,23", 0, ErrInvalidYuan}, {"12,34,567", 0, ErrInvalidYuan}, {"¥￥1", 0, ErrInvalidYuan}, {"1¥", 0, ErrInvalidYuan},
		{"1.", 0, ErrInvalidYuan}, {".1", 0, ErrInvalidYuan}, {"1..1", 0, ErrInvalidYuan}, {"1e2", 0, ErrInvalidYuan}, {"-1", 0, ErrInvalidYuan}, {"NaN", 0, ErrInvalidYuan}, {"", 0, ErrInvalidYuan}, {"1 2", 0, ErrInvalidYuan},
	}
	// testCase 是当前格式或边界场景。
	for _, testCase := range cases {
		// got、err 保存整数分及实际解析错误。
		got, err := ParseOrderAmountCents(testCase.raw)
		if got != testCase.want || !errors.Is(err, testCase.err) {
			t.Fatalf("金额解析边界失败：分=%d，错误=%v", got, err)
		}
	}
	if FormatCents(9250) != "92.50" || FormatCents(1) != "0.01" {
		t.Fatal("整数分元文本格式错误")
	}
}

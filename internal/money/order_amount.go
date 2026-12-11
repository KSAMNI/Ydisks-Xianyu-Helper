package money

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
)

// MaxOrderAmountCents 是单笔订单上限，单位分，对应一千万元。
const MaxOrderAmountCents int64 = 1_000_000_000

// ErrAmountOutOfRange 表示格式合法但超出单笔订单的合理范围。
var ErrAmountOutOfRange = errors.New("订单金额超出合理范围")

// orderAmountTextPattern 校验普通数字和严格三位千分组；小数必须完整，不接受科学计数法或内部空白。
var orderAmountTextPattern = regexp.MustCompile(`^(?:[0-9]+|[0-9]{1,3}(?:,[0-9]{3})+)(?:\.[0-9]+)?$`)

// ParseOrderAmountCents 将 raw 的元金额严格解析为整数分；接受一个人民币前缀和合法千分组，第三位小数起四舍五入。
// 返回金额不超过一千万元；格式错误和超限分别返回稳定错误，超长输入不会溢出，也不使用浮点数。
func ParseOrderAmountCents(raw string) (int64, error) {
	// text 是剥离外围空白与至多一个人民币符号后的金额文本。
	text := strings.TrimSpace(raw)
	if strings.HasPrefix(text, "¥") {
		text = strings.TrimSpace(strings.TrimPrefix(text, "¥"))
	} else if strings.HasPrefix(text, "￥") {
		text = strings.TrimSpace(strings.TrimPrefix(text, "￥"))
	}
	if !orderAmountTextPattern.MatchString(text) {
		return 0, ErrInvalidYuan
	}
	text = strings.ReplaceAll(text, ",", "")
	// wholeText、fraction 保存整数元与小数位，整数部分先去零以安全判定上限。
	wholeText, fraction, _ := strings.Cut(text, ".")
	wholeText = strings.TrimLeft(wholeText, "0")
	if len(wholeText) > 8 || len(wholeText) == 8 && wholeText > "10000000" {
		return 0, ErrAmountOutOfRange
	}
	// whole 保存整数元，空串表示零；长度上限已防止 ParseInt 溢出。
	whole := int64(0)
	if wholeText != "" {
		whole, _ = strconv.ParseInt(wholeText, 10, 64)
	}
	if whole == MaxOrderAmountCents/100 && strings.Trim(fraction, "0") != "" {
		return 0, ErrAmountOutOfRange
	}
	// padded 保证可读取分位与四舍五入位；cents 全程以整数累计。
	padded := fraction + "000"
	// cents 保存整数元与小数前两位合成的分金额，第三位小数仅用于整数进位。
	cents := whole*100 + int64(padded[0]-'0')*10 + int64(padded[1]-'0')
	if padded[2] >= '5' {
		cents++
	}
	if cents > MaxOrderAmountCents {
		return 0, ErrAmountOutOfRange
	}
	return cents, nil
}

// FormatCents 把 cents 的整数分格式化为两位小数的元文本，供持久化边界使用。
func FormatCents(cents int64) string {
	return strconv.FormatInt(cents/100, 10) + "." + string([]byte{'0' + byte(cents%100/10), '0' + byte(cents%10)})
}

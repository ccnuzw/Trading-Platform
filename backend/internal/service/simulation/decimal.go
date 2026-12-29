// Package simulation 是推演领域的业务逻辑层：输入校验、纯计算、候选生成与结果比较。
//
// 计算只读取显式传入的输入与规则版本，不读时钟、不取随机数、不访问网络（D6）：
// 同一快照与同一规则版本必须得到完全一致的金额、状态与排名。
package simulation

import (
	"errors"
	"math"
	"strconv"
	"strings"
)

// 金额解析错误。只在包内区分「格式不对」与「超出范围」，对外由 service 转成业务错误（E1）。
var (
	errAmountFormat   = errors.New("金额格式不正确")
	errAmountOverflow = errors.New("金额超出可表示范围")
)

// parseCents 把十进制金额字符串解析成整数分，最多两位小数。
//
// 用整数分而不是 float64：0.1+0.2 这类误差会让「毛利是否相同」「是否恰好持平」
// 这类判断随机翻转，而并列、切换点都建立在精确比较上。
func parseCents(s string) (int64, error) {
	if s == "" {
		return 0, errAmountFormat
	}
	negative := false
	if s[0] == '-' {
		negative = true
		s = s[1:]
	}
	whole, frac, err := splitAmount(s)
	if err != nil {
		return 0, err
	}
	magnitude := whole*100 + frac
	if negative {
		return -magnitude, nil
	}
	return magnitude, nil
}

// splitAmount 拆出整数部分与小数部分，返回整数部分的数值与以分为单位的小数部分。
//
// 小数部分返回 0..99；超过两位小数一律拒绝，不做四舍五入：静默改数会让用户看到的
// 输入与参与计算的数字对不上。
func splitAmount(s string) (whole, frac int64, err error) {
	if s == "" {
		return 0, 0, errAmountFormat
	}
	intPart, fracPart := s, ""
	if idx := strings.IndexByte(s, '.'); idx >= 0 {
		intPart, fracPart = s[:idx], s[idx+1:]
		// 「12.」既不是整数也不是两位小数，按格式错误处理。
		if fracPart == "" {
			return 0, 0, errAmountFormat
		}
	}
	if intPart == "" || len(fracPart) > 2 || !digitsOnly(intPart) || !digitsOnly(fracPart) {
		return 0, 0, errAmountFormat
	}
	whole, err = strconv.ParseInt(intPart, 10, 64)
	if err != nil {
		return 0, 0, errAmountOverflow
	}
	frac = fracDigits(fracPart)
	if whole > (math.MaxInt64-frac)/100 {
		return 0, 0, errAmountOverflow
	}
	return whole, frac, nil
}

// fracDigits 把一到两位小数转成分。
func fracDigits(s string) int64 {
	switch len(s) {
	case 0:
		return 0
	case 1:
		return int64(s[0]-'0') * 10
	default:
		return int64(s[0]-'0')*10 + int64(s[1]-'0')
	}
}

// digitsOnly 判断字符串是否只由数字组成；空串视为合法，由调用方决定是否允许为空。
func digitsOnly(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// formatCents 把整数分格式化成两位小数的十进制字符串，供价格及内部精度值使用。
//
// 直接在十进制数字串上插入小数点：转成无符号数取绝对值会在 int64 最小值处溢出。
func formatCents(v int64) string {
	digits := strconv.FormatInt(v, 10)
	negative := strings.HasPrefix(digits, "-")
	if negative {
		digits = digits[1:]
	}
	// 不足三位先补零，保证至少有一位整数和两位小数。
	for len(digits) < 3 {
		digits = "0" + digits
	}
	whole := digits[:len(digits)-2]
	frac := digits[len(digits)-2:]
	if negative {
		return "-" + whole + "." + frac
	}
	return whole + "." + frac
}

// formatYuan 把整数分金额按四舍五入输出为整元，避免逐笔舍入后再汇总。
func formatYuan(v int64) string {
	return formatWholeYuan(roundedYuan(v))
}

// formatWholeYuan 格式化已经按业务口径确定的整元金额。
func formatWholeYuan(v int64) string {
	return strconv.FormatInt(v, 10) + ".00"
}

// roundedYuan 返回整数分四舍五入到整元后的整数元，供比较与展示共用。
func roundedYuan(v int64) int64 {
	yuan := v / 100
	remainder := v % 100
	if remainder >= 50 {
		yuan++
	} else if remainder <= -50 {
		yuan--
	}
	return yuan
}

// checkedAdd 返回 a+b；溢出时 ok 为 false。
func checkedAdd(a, b int64) (int64, bool) {
	sum := a + b
	if (a > 0 && b > 0 && sum < 0) || (a < 0 && b < 0 && sum >= 0) {
		return 0, false
	}
	return sum, true
}

// checkedSub 返回 a-b；溢出时 ok 为 false。
func checkedSub(a, b int64) (int64, bool) {
	diff := a - b
	if (a >= 0 && b < 0 && diff < 0) || (a < 0 && b > 0 && diff > 0) {
		return 0, false
	}
	return diff, true
}

// checkedMul 返回 a*b；溢出时 ok 为 false。
func checkedMul(a, b int64) (int64, bool) {
	if a == 0 || b == 0 {
		return 0, true
	}
	// int64 最小值乘 -1 回绕后仍等于自身，除法检查会漏判，先单独挡掉。
	if (a == math.MinInt64 && b == -1) || (b == math.MinInt64 && a == -1) {
		return 0, false
	}
	product := a * b
	if product/b != a {
		return 0, false
	}
	return product, true
}

package model

import (
	"regexp"
	"strings"
)

var (
	// 公司名归一化：去除法律实体后缀、标点与空白，统一大小写。
	companySuffix = regexp.MustCompile(`(?i)\b(co\.?|corp\.?|corporation|inc\.?|incorporated|llc|ltd\.?|limited|gmbh|company|technologies|technology|tech)\b`)
	nonAlphaNum   = regexp.MustCompile(`[^0-9a-z\x{4e00}-\x{9fff}]+`)
)

// NormalizeCompany 归一化公司名，用于重复检测。
func NormalizeCompany(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = companySuffix.ReplaceAllString(s, " ")
	s = nonAlphaNum.ReplaceAllString(s, "")
	return s
}

// NormalizeEmail 归一化邮箱（小写、去首尾空格）。
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

var nonDigit = regexp.MustCompile(`\D+`)

// NormalizePhone 只保留数字；国内号码去掉 86 国家码。
func NormalizePhone(phone string) string {
	digits := nonDigit.ReplaceAllString(phone, "")
	digits = strings.TrimPrefix(digits, "86")
	return digits
}

var spaceRun = regexp.MustCompile(`\s+`)

// NormalizeName 归一化联系人姓名。
func NormalizeName(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	return spaceRun.ReplaceAllString(s, "")
}

package main

import (
	"regexp"
	"strings"
)

// Extraction 是本地 mock 模型从低分反馈中抽取的结构化结果。
type Extraction struct {
	Reasons     []string
	LastContact string
	Commitments []string
	Actions     []string
}

var reasonKeywords = []struct {
	keyword string
	label   string
}{
	{"价格", "价格/费用问题"},
	{"收费", "价格/费用问题"},
	{"服务", "服务态度问题"},
	{"态度", "服务态度问题"},
	{"质量", "产品质量问题"},
	{"故障", "产品质量问题"},
	{"物流", "物流配送问题"},
	{"配送", "物流配送问题"},
	{"延迟", "响应/交付延迟"},
	{"等待", "响应/交付延迟"},
	{"售后", "售后支持问题"},
	{"退款", "退款/退换问题"},
	{"退货", "退款/退换问题"},
	{"沟通", "沟通不畅"},
}

var (
	phoneRe = regexp.MustCompile(`1[3-9]\d{9}`)
	emailRe = regexp.MustCompile(`[\w.+-]+@[\w-]+\.[\w.]+`)
)

// Extract 是本地 mock 模型：基于规则从反馈文本中抽取信息并生成跟进动作。
func Extract(comment string) Extraction {
	var ext Extraction

	seen := map[string]bool{}
	for _, rk := range reasonKeywords {
		if strings.Contains(comment, rk.keyword) && !seen[rk.label] {
			seen[rk.label] = true
			ext.Reasons = append(ext.Reasons, rk.label)
		}
	}
	if len(ext.Reasons) == 0 {
		ext.Reasons = []string{"未明确分类的不满"}
	}

	if phone := phoneRe.FindString(comment); phone != "" {
		ext.LastContact = "电话 " + phone
	} else if email := emailRe.FindString(comment); email != "" {
		ext.LastContact = "邮件 " + email
	} else {
		ext.LastContact = "暂无记录"
	}

	for _, seg := range splitSentences(comment) {
		if strings.Contains(seg, "承诺") || strings.Contains(seg, "答应") ||
			strings.Contains(seg, "会尽快") || strings.Contains(seg, "将会") {
			ext.Commitments = append(ext.Commitments, seg)
		}
	}

	for _, reason := range ext.Reasons {
		ext.Actions = append(ext.Actions, "针对「"+reason+"」联系客户说明改进方案")
	}
	ext.Actions = append(ext.Actions, "回访客户确认问题是否解决")
	if len(ext.Commitments) > 0 {
		ext.Actions = append(ext.Actions, "核对并兑现已有承诺")
	}
	return ext
}

func splitSentences(text string) []string {
	fields := strings.FieldsFunc(text, func(r rune) bool {
		return r == '。' || r == '！' || r == '？' || r == '!' || r == '?' || r == ';' || r == '；'
	})
	var out []string
	for _, f := range fields {
		if t := strings.TrimSpace(f); t != "" {
			out = append(out, t)
		}
	}
	return out
}

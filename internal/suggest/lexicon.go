package suggest

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

var knownTerms = []string{
	"Q1", "Q2", "Q3", "Q4",
	"预算", "市场", "方案", "渠道", "额度", "内容", "投放", "线下", "线上",
	"活动", "排期", "发布会", "确认", "反馈", "评审", "合同", "续约", "报价",
	"测试", "上线", "需求", "设计", "项目", "进度", "会议", "周会", "材料",
	"汇总", "建议", "说明", "调整", "分配", "附件", "明细", "更新", "截止",
	"同步", "沟通", "对齐", "汇报", "提交", "审核", "安排", "讨论", "回复",
	"年度", "季度", "客户", "销售", "招聘", "培训", "复盘", "目标", "节点",
}

var actionTerms = []string{
	"确认", "反馈", "审核", "评审", "对齐", "同步", "汇报", "沟通", "安排",
	"提交", "更新", "讨论", "回复", "汇总", "汇报", "复盘",
}

var addressPrefix = regexp.MustCompile(`(?i)^\s*(?:re|fw|fwd|回复|转发)\s*[:：]\s*`)
var punctuation = regexp.MustCompile(`[\s\p{P}\p{S}]+`)
var asciiToken = regexp.MustCompile(`[A-Za-z]+[0-9]*|[0-9]+(?:[A-Za-z]+)?`)
var dateToken = regexp.MustCompile(`(?:\d{4}[年/-])?\d{1,2}[月/-]\d{1,2}日?|本周[一二三四五六日天]|下周[一二三四五六日天]|周[一二三四五六日天]|今天|明天|后天`)

func clean(value string) string {
	value = strings.TrimSpace(value)
	value = addressPrefix.ReplaceAllString(value, "")
	return strings.Join(strings.Fields(value), " ")
}

func canonical(value string) string {
	value = strings.ToLower(clean(value))
	return punctuation.ReplaceAllString(value, "")
}

func tokenSet(value string) map[string]bool {
	result := make(map[string]bool)
	lower := strings.ToLower(value)
	for _, term := range knownTerms {
		if strings.Contains(lower, strings.ToLower(term)) {
			result[term] = true
		}
	}
	for _, token := range asciiToken.FindAllString(value, -1) {
		if len(token) >= 2 {
			result[strings.ToUpper(token)] = true
		}
	}
	for _, token := range dateToken.FindAllString(value, -1) {
		result[token] = true
	}
	return result
}

func sortedTokens(set map[string]bool) []string {
	result := make([]string, 0, len(set))
	for token := range set {
		result = append(result, token)
	}
	sort.Slice(result, func(i, j int) bool {
		if len([]rune(result[i])) != len([]rune(result[j])) {
			return len([]rune(result[i])) > len([]rune(result[j]))
		}
		return result[i] < result[j]
	})
	return result
}

func firstAction(body string) string {
	for _, action := range actionTerms {
		if strings.Contains(body, action) {
			return action
		}
	}
	return "沟通"
}

func firstDeadline(body string) string {
	return dateToken.FindString(body)
}

func runeLen(value string) int {
	return utf8.RuneCountInString(strings.TrimSpace(value))
}

func trimRunes(value string, limit int) string {
	value = strings.TrimSpace(value)
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return strings.TrimSpace(string(runes[:limit]))
}

func isGreetingLine(line string) bool {
	line = strings.TrimSpace(line)
	if line == "" {
		return true
	}
	lower := strings.ToLower(line)
	for _, greeting := range []string{"你们好", "大家好", "你好", "您好", "hi", "hello", "谢谢", "感谢", "祝好", "此致"} {
		if strings.HasPrefix(lower, greeting) {
			return true
		}
	}
	if strings.Contains(lower, "你们好") || strings.Contains(lower, "大家好") {
		return true
	}
	if runeLen(line) <= 14 && strings.ContainsAny(line, "、，,") && len(tokenSet(line)) == 0 {
		return true
	}
	return false
}

func splitClauses(body string) []string {
	fields := strings.FieldsFunc(body, func(r rune) bool {
		return strings.ContainsRune("。！？!?；;\n", r)
	})
	result := make([]string, 0, len(fields))
	for _, field := range fields {
		field = strings.TrimSpace(field)
		if field != "" {
			result = append(result, field)
		}
	}
	return result
}

func primaryTopic(body string) string {
	clauses := splitClauses(body)
	for _, clause := range clauses {
		if isGreetingLine(clause) {
			continue
		}
		clause = strings.TrimSpace(clause)
		for _, cut := range []string{"我已经", "我们已经", "已经", "需要", "希望", "麻烦", "请", "想", "会"} {
			if index := strings.Index(clause, cut); index > 5 {
				clause = clause[:index]
				break
			}
		}
		clause = strings.Trim(clause, " ，,、：:")
		if clause != "" {
			return trimRunes(clause, 26)
		}
	}
	return "本次事项"
}

func recipientLabel(recipients []Recipient) string {
	names := make([]string, 0, len(recipients))
	for _, recipient := range recipients {
		if strings.TrimSpace(recipient.Name) != "" {
			names = append(names, recipient.Name)
		}
	}
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	case 2:
		return names[0] + "、" + names[1]
	default:
		return names[0] + "等" + strconv.Itoa(len(names)) + "位"
	}
}

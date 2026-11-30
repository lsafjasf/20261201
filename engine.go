package main

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// splitSentences 按中英文句末标点切句，保留标点。
func splitSentences(text string) []string {
	var out []string
	start := 0
	for i, r := range text {
		if r == '。' || r == '！' || r == '？' || r == '.' || r == '!' || r == '?' || r == '\n' {
			end := i + utf8.RuneLen(r)
			if seg := strings.TrimSpace(text[start:end]); seg != "" {
				out = append(out, seg)
			}
			start = end
		}
	}
	if seg := strings.TrimSpace(text[start:]); seg != "" {
		out = append(out, seg)
	}
	return out
}

// mockModelFindings 是本地 mock 模型：确定性地给出风格类建议。
func mockModelFindings(sentence string) []Finding {
	var out []Finding
	add := func(id, name, msg, sug string) {
		out = append(out, Finding{
			RuleID: id, RuleName: name, Source: "mock-model",
			Severity: "info", Message: msg, Suggestion: sug,
		})
	}
	if n := utf8.RuneCountInString(sentence); n > 45 {
		add("mock-long-sentence", "长句检测", "句子过长，可能影响阅读节奏", "建议拆分为两个短句")
	}
	if strings.Contains(sentence, "！！") || strings.Contains(sentence, "!!") {
		add("mock-exclaim", "感叹号连用", "连续感叹号语气过强", "保留一个感叹号即可")
	}
	for _, w := range []string{"非常", "十分", "极其"} {
		if strings.Count(sentence, w) >= 2 {
			add("mock-intensifier", "程度副词堆叠", "程度副词重复使用，显得夸张", "删减至一处或改用具体事实")
			break
		}
	}
	if strings.Contains(sentence, "最好的") || strings.Contains(sentence, "第一") || strings.Contains(sentence, "100%") {
		add("mock-absolute", "绝对化用语", "含绝对化表述，存在合规风险", "改为可验证的客观描述")
	}
	return out
}

// checkText 用指定规范检查文本，同一句的多条命中并列返回。
func checkText(text string, rs *RuleSet, exceptions []Exception) []SentenceFindings {
	sentences := splitSentences(text)
	result := make([]SentenceFindings, 0, len(sentences))
	for idx, sentence := range sentences {
		sf := SentenceFindings{Sentence: sentence, Index: idx}
		for _, rule := range rs.Rules {
			if !rule.Enabled {
				continue
			}
			re, err := regexp.Compile(rule.Pattern)
			if err != nil || !re.MatchString(sentence) {
				continue
			}
			f := Finding{
				RuleSetID: rs.ID, RuleSetVersion: rs.Version,
				RuleID: rule.ID, RuleName: rule.Name, Source: "rule",
				Severity: rule.Severity, Message: rule.Message,
				Suggestion: rule.Suggestion,
			}
			for _, e := range exceptions {
				if e.RuleID == rule.ID && strings.Contains(sentence, e.Scope) {
					f.Excepted = true
					break
				}
			}
			sf.Findings = append(sf.Findings, f)
		}
		for _, f := range mockModelFindings(sentence) {
			f.RuleSetID = rs.ID
			f.RuleSetVersion = rs.Version
			sf.Findings = append(sf.Findings, f)
		}
		if len(sf.Findings) > 1 {
			sf.Conflict = true
		}
		if len(sf.Findings) > 0 {
			result = append(result, sf)
		}
	}
	return result
}

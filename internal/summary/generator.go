package summary

import (
	"strings"

	"summaryapp/internal/model"
)

// citationRe 匹配正文 / 摘要中的引用标记 [1]、[12] 等。
// 不依赖 regexp 之外的第三方库；regexp 属于标准库。

// splitSentences 按中英文句末标点切句，保留非空句子并去掉首尾空白。
func splitSentences(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	var sentences []string
	var current strings.Builder
	runes := []rune(text)
	for idx := 0; idx < len(runes); idx++ {
		r := runes[idx]
		current.WriteRune(r)
		if r == '。' || r == '！' || r == '？' || r == ';' || r == '；' || r == '\n' {
			s := strings.TrimSpace(current.String())
			if s != "" {
				sentences = append(sentences, s)
			}
			current.Reset()
		}
	}
	if s := strings.TrimSpace(current.String()); s != "" {
		sentences = append(sentences, s)
	}
	return sentences
}

// stripCitations 移除句末引用标记，便于展示纯文本片段。
func stripCitations(sentence string) string {
	var b strings.Builder
	depth := 0
	for _, r := range sentence {
		if r == '[' {
			depth++
			continue
		}
		if r == ']' && depth > 0 {
			depth--
			continue
		}
		if depth == 0 {
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}

// citationsIn 返回文本中出现的引用编号（保持顺序、去重）。
func citationsIn(text string) []int {
	seen := map[int]bool{}
	var ids []int
	num := 0
	inBracket := false
	hasDigit := false
	flush := func() {
		if inBracket && hasDigit && num > 0 && !seen[num] {
			seen[num] = true
			ids = append(ids, num)
		}
		num = 0
		hasDigit = false
		inBracket = false
	}
	for _, r := range text {
		switch {
		case r == '[':
			inBracket = true
			num = 0
			hasDigit = false
		case r >= '0' && r <= '9' && inBracket:
			num = num*10 + int(r-'0')
			hasDigit = true
		case r == ']':
			flush()
		default:
			if inBracket {
				inBracket = false
				num = 0
				hasDigit = false
			}
		}
	}
	return ids
}

// Generate 用本地确定性规则模拟模型，根据长度生成摘要。
func Generate(body string, length model.SummaryLen) string {
	sentences := splitSentences(body)
	if len(sentences) == 0 {
		return ""
	}
	switch length {
	case model.LenShort:
		return buildShort(sentences)
	case model.LenBullets:
		return buildBullets(sentences)
	default:
		return buildStandard(sentences)
	}
}

func buildShort(sentences []string) string {
	target := 2
	if len(sentences) < target {
		target = len(sentences)
	}
	picked := uniformPick(sentences, target)
	return joinSentences(picked)
}

func buildStandard(sentences []string) string {
	target := len(sentences)
	if target > 4 {
		target = 4
	}
	picked := uniformPick(sentences, target)
	return joinSentences(picked)
}

func buildBullets(sentences []string) string {
	target := len(sentences)
	if target > 5 {
		target = 5
	}
	picked := uniformPick(sentences, target)
	var b strings.Builder
	for idx, s := range picked {
		if idx > 0 {
			b.WriteByte('\n')
		}
		b.WriteString("- ")
		b.WriteString(s)
	}
	return b.String()
}

// uniformPick 在句子序列中均匀抽取 target 条，首句必选且保持原顺序。
func uniformPick(sentences []string, target int) []string {
	if target >= len(sentences) {
		return append([]string(nil), sentences...)
	}
	picked := make([]string, 0, target)
	picked = append(picked, sentences[0])
	if target == 1 {
		return picked
	}
	step := float64(len(sentences)-1) / float64(target-1)
	used := map[int]bool{0: true}
	for k := 1; k < target; k++ {
		idx := int(float64(k)*step + 0.5)
		for used[idx] {
			idx++
			if idx >= len(sentences) {
				idx = len(sentences) - 1
			}
		}
		used[idx] = true
		picked = append(picked, sentences[idx])
	}
	return picked
}

func joinSentences(sentences []string) string {
	var b strings.Builder
	for idx, s := range sentences {
		if idx > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(s)
	}
	return b.String()
}

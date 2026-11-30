package main

import (
	"crypto/sha1"
	"encoding/hex"
	"regexp"
	"strings"
)

// mockExtract 是本地 mock 模型：从转写稿中提取行动项。
// 约定：以 "- " 或 "TODO:" 开头的行为行动项；
// "@姓名" 为负责人，"YYYY-MM-DD" 为截止日期。
// 返回去重合并后的条目及每个 key 的全部来源行号。
func mockExtract(transcript string) ([]ExtractedItem, map[string][]int) {
	var out []ExtractedItem
	for i, line := range strings.Split(transcript, "\n") {
		text := strings.TrimSpace(line)
		var body string
		switch {
		case strings.HasPrefix(text, "- "):
			body = strings.TrimSpace(strings.TrimPrefix(text, "- "))
		case strings.HasPrefix(text, "TODO:"):
			body = strings.TrimSpace(strings.TrimPrefix(text, "TODO:"))
		default:
			continue
		}
		if body == "" {
			continue
		}
		item := ExtractedItem{Line: i + 1}
		item.Assignee, body = extractAssignee(body)
		item.DueDate, body = extractDueDate(body)
		item.Text = strings.TrimSpace(body)
		if item.Text == "" {
			continue
		}
		item.Key = normalizeKey(item.Text)
		out = append(out, item)
	}
	return mergeDuplicates(out)
}

var (
	assigneeRe = regexp.MustCompile(`@([^\s@，,。.;；:：]+)`)
	dueRe      = regexp.MustCompile(`\b(\d{4}-\d{2}-\d{2})\b`)
)

func extractAssignee(s string) (string, string) {
	m := assigneeRe.FindStringSubmatchIndex(s)
	if m == nil {
		return "", s
	}
	name := s[m[2]:m[3]]
	rest := strings.TrimSpace(s[:m[0]] + " " + s[m[1]:])
	return name, rest
}

func extractDueDate(s string) (string, string) {
	m := dueRe.FindStringSubmatchIndex(s)
	if m == nil {
		return "", s
	}
	date := s[m[2]:m[3]]
	rest := strings.TrimSpace(s[:m[0]] + " " + s[m[1]:])
	return date, rest
}

// normalizeKey 生成规范化文本键：小写、去除空白与标点。
func normalizeKey(text string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(text) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r >= 0x4e00 && r <= 0x9fff: // 中日韩统一表意文字
			b.WriteRune(r)
		}
	}
	return b.String()
}

// stableID 由规范化键派生稳定标识。
func stableID(key string) string {
	sum := sha1.Sum([]byte(key))
	return "ai-" + hex.EncodeToString(sum[:])[:10]
}

// mergeDuplicates 合并同一次提取中的重复项，保留全部来源行号。
func mergeDuplicates(items []ExtractedItem) ([]ExtractedItem, map[string][]int) {
	order := []string{}
	byKey := map[string]*ExtractedItem{}
	sources := map[string][]int{}
	for _, it := range items {
		if existing, ok := byKey[it.Key]; ok {
			existing.Line = min(existing.Line, it.Line)
			sources[it.Key] = append(sources[it.Key], it.Line)
			if existing.Assignee == "" {
				existing.Assignee = it.Assignee
			}
			if existing.DueDate == "" {
				existing.DueDate = it.DueDate
			}
			continue
		}
		cp := it
		byKey[it.Key] = &cp
		order = append(order, it.Key)
		sources[it.Key] = []int{it.Line}
	}
	out := make([]ExtractedItem, 0, len(order))
	for _, k := range order {
		out = append(out, *byKey[k])
	}
	return out, sources
}

// sortedUnique 返回升序去重后的行号。
func sortedUnique(nums []int) []int {
	seen := map[int]bool{}
	var out []int
	for _, ln := range nums {
		if !seen[ln] {
			seen[ln] = true
			out = append(out, ln)
		}
	}
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j] < out[i] {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

// tokenOverlap 计算两个规范化键的字符-bigram 重合度，用于识别"改写"。
func tokenOverlap(a, b string) float64 {
	if a == "" || b == "" {
		return 0
	}
	grams := func(s string) map[string]bool {
		m := map[string]bool{}
		r := []rune(s)
		if len(r) == 1 {
			m[s] = true
			return m
		}
		for i := 0; i+1 < len(r); i++ {
			m[string(r[i:i+2])] = true
		}
		return m
	}
	ga, gb := grams(a), grams(b)
	inter := 0
	for g := range ga {
		if gb[g] {
			inter++
		}
	}
	union := len(ga) + len(gb) - inter
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

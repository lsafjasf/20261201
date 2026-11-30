package main

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	quotePattern    = regexp.MustCompile(`“[^”]*”|「[^」]*」|『[^』]*』|《[^》]*》|"[^"]*"|'[^']*'|\x60[^\x60]*\x60`)
	numberPattern   = regexp.MustCompile(`(?:\d{4}年\d{1,2}月\d{1,2}日|\d{1,2}月\d{1,2}日|[0-9０-９]+(?:[.,][0-9０-９]+)?(?:%|％|分钟|小时|天|周|个月|年|月|日|元|人|次|项|个|GB|MB|KB|ms|毫秒|秒)?)`)
	negationPattern = regexp.MustCompile(`(?:尚未|并非|不得|不能|不会|不再|无需|没有|未被|未|不|无|非|禁止|避免)`)
)

type guard struct {
	kind  string
	value string
	count int
}

type protectionReport struct {
	Items  []ProtectedItem
	Guards []guard
	Counts ProtectionCount
}

type byteSpan struct {
	start int
	end   int
}

func inspectProtection(text string, glossary []string) protectionReport {
	report := protectionReport{}
	seen := map[string]bool{}

	add := func(kind, label, value, scope string, count int) {
		if value == "" || count == 0 {
			return
		}
		key := kind + "\x00" + value + "\x00" + scope
		if seen[key] {
			return
		}
		seen[key] = true
		report.Items = append(report.Items, ProtectedItem{
			Kind: kind, Label: label, Value: value, Scope: scope, Occurrences: count,
		})
		guardValue := value
		if kind == "negation" {
			guardValue = scope
		}
		report.Guards = append(report.Guards, guard{kind: kind, value: guardValue, count: count})
		switch kind {
		case "term":
			report.Counts.Terms++
		case "number":
			report.Counts.Numbers++
		case "quote":
			report.Counts.Quotes++
		case "negation":
			report.Counts.Negations++
		}
	}

	terms := append([]string(nil), glossary...)
	sort.Slice(terms, func(i, j int) bool {
		return utf8.RuneCountInString(terms[i]) > utf8.RuneCountInString(terms[j])
	})
	for _, term := range terms {
		term = strings.TrimSpace(term)
		if term == "" {
			continue
		}
		add("term", "术语", term, "", strings.Count(text, term))
	}

	for _, match := range quotePattern.FindAllString(text, -1) {
		add("quote", "引用", match, "", strings.Count(text, match))
	}

	for _, loc := range numberPattern.FindAllStringIndex(text, -1) {
		if !numberBoundary(text, loc[0], loc[1]) {
			continue
		}
		value := text[loc[0]:loc[1]]
		add("number", "数字", value, "", strings.Count(text, value))
	}

	for _, loc := range negationPattern.FindAllStringIndex(text, -1) {
		scope := negationScope(text, loc[0], loc[1])
		add("negation", "否定范围", text[loc[0]:loc[1]], scope, strings.Count(text, scope))
	}

	return report
}

func numberBoundary(text string, start, end int) bool {
	if start > 0 {
		r, _ := utf8.DecodeLastRuneInString(text[:start])
		if unicode.IsLetter(r) && r < utf8.RuneSelf {
			return false
		}
	}
	if end < len(text) {
		r, _ := utf8.DecodeRuneInString(text[end:])
		if unicode.IsLetter(r) && r < utf8.RuneSelf {
			return false
		}
	}
	return true
}

func negationScope(text string, start, tokenEnd int) string {
	end := len(text)
	for index, r := range text[tokenEnd:] {
		if strings.ContainsRune("，,；;。！？!?\n", r) {
			end = tokenEnd + index
			break
		}
	}
	return strings.TrimSpace(text[start:end])
}

func missingGuards(original, proposed string, glossary []string) []ProtectedItem {
	report := inspectProtection(original, glossary)
	missing := make([]ProtectedItem, 0)
	for _, item := range report.Items {
		value := item.Value
		if item.Kind == "negation" {
			value = item.Scope
		}
		if strings.Count(proposed, value) < item.Occurrences {
			missing = append(missing, item)
		}
	}
	return missing
}

func protectedSpans(text string, report protectionReport) []byteSpan {
	spans := make([]byteSpan, 0)
	for _, item := range report.Items {
		value := item.Value
		if item.Kind == "negation" {
			value = item.Scope
		}
		for offset := 0; offset < len(text); {
			index := strings.Index(text[offset:], value)
			if index < 0 {
				break
			}
			start := offset + index
			spans = append(spans, byteSpan{start: start, end: start + len(value)})
			offset = start + len(value)
		}
	}
	return spans
}

func overlapsProtected(start, end int, spans []byteSpan) bool {
	for _, span := range spans {
		if start < span.end && end > span.start {
			return true
		}
	}
	return false
}

func uniqueProtectionItems(items []ProtectedItem) []ProtectedItem {
	seen := map[string]bool{}
	out := make([]ProtectedItem, 0, len(items))
	for _, item := range items {
		key := item.Kind + "\x00" + item.Value + "\x00" + item.Scope
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, item)
	}
	return out
}

func protectionCounts(items []ProtectedItem) ProtectionCount {
	counts := ProtectionCount{}
	for _, item := range items {
		switch item.Kind {
		case "term":
			counts.Terms++
		case "number":
			counts.Numbers++
		case "quote":
			counts.Quotes++
		case "negation":
			counts.Negations++
		}
	}
	return counts
}

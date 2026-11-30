package main

import (
	"fmt"
	"regexp"
	"strings"
)

// This file is the local mock "model": deterministic, no network calls.

var (
	numberFactRe = regexp.MustCompile(`\d+(?:\.\d+)?%?`)
	dateFactRe   = regexp.MustCompile(`\d{4}[-/年]\d{1,2}([-/月]\d{1,2}日?)?`)
)

// ExtractFacts pulls shared facts (numbers, dates, named entities) from text.
// Variants are checked against the source's facts to detect staleness.
func ExtractFacts(text string) []string {
	seen := map[string]bool{}
	facts := []string{}
	add := func(f string) {
		f = strings.TrimSpace(f)
		if f != "" && !seen[f] {
			seen[f] = true
			facts = append(facts, f)
		}
	}
	for _, m := range dateFactRe.FindAllString(text, -1) {
		add(m)
	}
	// Mask dates before scanning numbers so date parts aren't duplicated.
	masked := dateFactRe.ReplaceAllString(text, " ")
	for _, m := range numberFactRe.FindAllString(masked, -1) {
		add(m)
	}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") {
			add(strings.TrimLeft(line, "# "))
		}
	}
	return facts
}

// MissingFacts returns source facts absent from the variant content.
func MissingFacts(sourceFacts []string, content string) []string {
	missing := []string{}
	for _, f := range sourceFacts {
		if !strings.Contains(content, f) {
			missing = append(missing, f)
		}
	}
	return missing
}

func splitSentences(text string) []string {
	fields := strings.FieldsFunc(text, func(r rune) bool {
		return r == '。' || r == '！' || r == '？' || r == '.' || r == '!' || r == '?' || r == '\n'
	})
	out := []string{}
	for _, f := range fields {
		if t := strings.TrimSpace(f); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func truncate(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

// MockGenerate produces a variant of the given kind from the source document.
func MockGenerate(kind string, d *Document) string {
	sentences := splitSentences(d.Content)
	facts := d.Facts
	factLine := ""
	if len(facts) > 0 {
		factLine = strings.Join(facts, " | ")
	}
	switch kind {
	case KindSummary:
		n := 3
		if len(sentences) < n {
			n = len(sentences)
		}
		body := strings.Join(sentences[:n], "。")
		if body != "" {
			body += "。"
		}
		return fmt.Sprintf("【摘要】%s\n关键事实: %s", body, factLine)
	case KindSocial:
		hook := ""
		if len(sentences) > 0 {
			hook = truncate(sentences[0], 60)
		}
		return fmt.Sprintf("📢 %s\n\n关键数据: %s\n\n#内容精选 #干货分享", hook, factLine)
	case KindEmail:
		hook := ""
		if len(sentences) > 0 {
			hook = truncate(sentences[0], 80)
		}
		return fmt.Sprintf("您好，\n\n想与您分享一篇内容《%s》。%s。\n\n核心信息: %s\n\n期待您的反馈。",
			d.Title, hook, factLine)
	}
	return ""
}

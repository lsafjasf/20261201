package mock

import (
	"sort"
	"strings"
)

// stopwords are ignored when auto-naming a group.
var stopwords = map[string]bool{
	"的": true, "了": true, "吗": true, "呢": true, "是": true, "我": true,
	"你": true, "在": true, "和": true, "就": true, "都": true, "也": true,
	"不": true, "有": true, "这": true, "那": true, "个": true, "么": true,
	"怎": true, "么办": true, "为": true, "什": true, "如何": true, "怎么": true,
	"怎么办": true, "请问": true, "哪里": true, "哪些": true, "什么": true,
	"可以": true, "一下": true, "需要": true, "怎们": true, "样": true,
	"the": true, "a": true, "an": true, "is": true, "to": true, "of": true,
	"and": true, "or": true, "in": true, "on": true, "how": true, "what": true,
	"why": true, "i": true, "my": true, "me": true, "do": true, "does": true,
}

// isSingleCJK reports whether tok is a lone CJK character; those are too
// ambiguous to be useful in a group name.
func isSingleCJK(tok string) bool {
	runes := []rune(tok)
	return len(runes) == 1 && isCJK(runes[0])
}

// SuggestName builds a short human-readable group name. Tokens shared by at
// least two questions make the best names; for singleton groups it falls
// back to a truncated representative question.
func (m *Model) SuggestName(texts []string) string {
	if len(texts) == 0 {
		return "未命名主题"
	}
	if len(texts) == 1 {
		return truncate(texts[0], 14)
	}
	freq := map[string]int{}
	for _, t := range texts {
		seen := map[string]bool{}
		for _, tok := range Tokenize(t) {
			if stopwords[tok] || seen[tok] || isSingleCJK(tok) {
				continue
			}
			seen[tok] = true
			freq[tok]++
		}
	}
	type kv struct {
		tok string
		n   int
	}
	var ranked []kv
	for tok, n := range freq {
		ranked = append(ranked, kv{tok, n})
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].n != ranked[j].n {
			return ranked[i].n > ranked[j].n
		}
		return ranked[i].tok < ranked[j].tok
	})
	var parts []string
	for _, p := range ranked {
		if len(texts) > 1 && p.n < 2 {
			break // only shared tokens are meaningful across questions
		}
		if len(parts) == 3 {
			break
		}
		parts = append(parts, p.tok)
	}
	if len(parts) == 0 {
		return truncate(texts[0], 14)
	}
	return strings.Join(parts, " / ")
}

func truncate(s string, n int) string {
	runes := []rune(strings.TrimSpace(s))
	if len(runes) <= n {
		return string(runes)
	}
	return string(runes[:n]) + "…"
}

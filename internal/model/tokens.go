package model

import (
	"strings"
	"unicode"
)

// tokenize lower-cases text and emits latin words/numbers plus CJK bigrams,
// single Han characters (stop characters excluded) and CJK bigrams, so both
// English keywords and short Chinese phrases can be matched without any
// external NLP dependency.
func tokenize(s string) []string {
	s = strings.ToLower(s)
	var tokens []string
	var latin strings.Builder
	var cjk []rune

	flushLatin := func() {
		if latin.Len() >= 2 {
			tokens = append(tokens, latin.String())
		}
		latin.Reset()
	}
	flushCJK := func() {
		for i, r := range cjk {
			if !cjkStop[r] {
				tokens = append(tokens, string(r))
			}
			if i+1 < len(cjk) {
				tokens = append(tokens, string(cjk[i:i+2]))
			}
		}
		cjk = nil
	}

	for _, r := range s {
		switch {
		case unicode.Is(unicode.Han, r):
			flushLatin()
			cjk = append(cjk, r)
		case isLatinOrDigit(r):
			flushCJK()
			latin.WriteRune(r)
		default:
			flushLatin()
			flushCJK()
		}
	}
	flushLatin()
	flushCJK()
	return tokens
}

// cjkStop lists function/question characters that carry no topic meaning.
var cjkStop = map[rune]bool{
	'的': true, '了': true, '是': true, '在': true, '有': true,
	'和': true, '与': true, '及': true, '或': true, '吗': true,
	'呢': true, '什': true, '么': true, '多': true, '少': true,
	'如': true, '何': true, '哪': true, '里': true, '个': true,
	'些': true, '这': true, '那': true, '公': true, '司': true,
	'需': true, '要': true, '可': true, '以': true, '为': true,
}

func isLatinOrDigit(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r >= 128 && unicode.IsLetter(r) && !unicode.Is(unicode.Han, r)
}

func uniqueTokens(tokens []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(tokens))
	for _, t := range tokens {
		if _, ok := seen[t]; ok {
			continue
		}
		seen[t] = struct{}{}
		out = append(out, t)
	}
	return out
}

// vagueFollowups are short Chinese continuations that carry no searchable topic.
var vagueFollowups = map[string]bool{
	"还有呢": true, "还有什么": true, "继续": true, "继续说": true,
	"然后呢": true, "再说说": true, "再说详细点": true, "详细一点": true,
	"详细点": true, "展开说说": true, "具体点": true, "具体说说": true,
	"more": true, "continue": true, "go on": true,
}

// isVague reports whether the question relies entirely on conversation context.
func isVague(question string, tokens []string) bool {
	q := strings.ToLower(strings.TrimRightFunc(strings.TrimSpace(question), func(r rune) bool {
		return unicode.IsPunct(r) || unicode.IsSpace(r)
	}))
	if vagueFollowups[q] {
		return true
	}
	if len([]rune(q)) <= 3 && len(tokens) <= 1 {
		return true
	}
	return false
}

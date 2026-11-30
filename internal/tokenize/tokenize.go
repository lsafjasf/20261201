// Package tokenize turns text into weighted tokens for retrieval.
//
// Strategy (no external deps):
//   - Latin/digit runs are lowercased whole words.
//   - CJK characters produce unigrams plus overlapping bigrams, which gives
//     decent phrase matching for Chinese without a dictionary.
//   - Common English stop words and single CJK particles are dropped.
package tokenize

import (
	"strings"
	"unicode"
)

var stopEn = map[string]bool{
	"a": true, "an": true, "and": true, "are": true, "as": true, "at": true,
	"be": true, "but": true, "by": true, "for": true, "if": true, "in": true,
	"into": true, "is": true, "it": true, "its": true, "of": true, "on": true,
	"or": true, "such": true, "that": true, "the": true, "their": true,
	"then": true, "there": true, "these": true, "they": true, "this": true,
	"to": true, "was": true, "will": true, "with": true, "what": true,
	"when": true, "where": true, "which": true, "who": true,
	"do": true, "does": true, "did": true, "from": true, "about": true,
	"can": true, "i": true, "you": true, "we": true, "he": true, "she": true,
}

var stopCjk = map[string]bool{
	"的": true, "了": true, "和": true, "是": true, "在": true, "我": true,
	"有": true, "就": true, "不": true, "人": true, "都": true, "一": true,
	"上": true, "也": true, "很": true, "到": true, "说": true, "要": true,
	"去": true, "你": true, "会": true, "着": true, "没": true, "看": true,
	"好": true, "自己": true, "这": true, "那": true, "吗": true, "呢": true,
	"吧": true, "啊": true, "把": true, "被": true, "让": true, "与": true,
	"及": true, "或": true, "之": true, "其": true, "为": true, "对": true,
}

func isCJK(r rune) bool {
	return unicode.Is(unicode.Han, r) ||
		unicode.Is(unicode.Hiragana, r) ||
		unicode.Is(unicode.Katakana, r) ||
		unicode.Is(unicode.Hangul, r)
}

// Tokens returns the ordered, deduplicated token list for text.
func Tokens(text string) []string {
	seen := make(map[string]bool)
	var out []string
	add := func(tok string) {
		if !seen[tok] {
			seen[tok] = true
			out = append(out, tok)
		}
	}

	runes := []rune(text)
	var latin strings.Builder
	var cjkRun []rune

	flushLatin := func() {
		if latin.Len() > 0 {
			word := strings.ToLower(latin.String())
			if !stopEn[word] {
				add(word)
			}
			latin.Reset()
		}
	}
	flushCJK := func() {
		for i, r := range cjkRun {
			uni := string(r)
			if !stopCjk[uni] {
				add(uni)
			}
			if i+1 < len(cjkRun) {
				bi := string(cjkRun[i : i+2])
				if !stopCjk[bi] {
					add(bi)
				}
			}
		}
		cjkRun = cjkRun[:0]
	}

	for _, r := range runes {
		switch {
		case isCJK(r):
			flushLatin()
			cjkRun = append(cjkRun, r)
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			flushCJK()
			latin.WriteRune(unicode.ToLower(r))
		default:
			flushLatin()
			flushCJK()
		}
	}
	flushLatin()
	flushCJK()
	return out
}

// Weighted returns token -> weight. Bigrams and Latin words outweigh CJK
// unigrams so multi-character matches rank above single-character matches.
func Weighted(text string) map[string]float64 {
	weights := make(map[string]float64)
	for _, tok := range Tokens(text) {
		switch {
		case len([]rune(tok)) >= 2 && isCJK([]rune(tok)[0]):
			weights[tok] = 3
		case len(tok) >= 2:
			weights[tok] = 2.5
		default:
			weights[tok] = 1
		}
	}
	return weights
}

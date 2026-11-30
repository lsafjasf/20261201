package main

import (
	"crypto/sha1"
	"encoding/hex"
	"sort"
	"strings"
	"unicode"
)

// Analyzer is the local mock "model". It can later be swapped for a real LLM.
type Analyzer struct {
	synonymGroups [][]string
	aliasToCanon  map[string]string
	topicLexicon  map[string][]string
	positiveCues  []string
	negativeCues  []string
}

func NewAnalyzer() *Analyzer {
	a := &Analyzer{
		synonymGroups: [][]string{
			{"远程办公", "remote work", "居家办公", "work from home", "wfh", "在家办公", "fully remote"},
			{"加班", "overtime", "996", "工时"},
			{"ai", "人工智能", "ai 工具", "ai tools", "artificial intelligence", "大模型"},
			{"薪酬", "salary", "compensation", "工资", "薪资", "salary bands", "salary ranges", "compensation bands"},
			{"入职培训", "onboarding", "新人培训", "remote onboarding"},
			{"团队协作", "collaboration", "团队合作", "沟通", "communication"},
			{"晋升", "promotion", "成长", "career growth"},
		},
		topicLexicon: map[string][]string{
			"远程办公":  {"远程", "remote", "居家办公", "work from home", "wfh", "在家办公", "on site", "办公室", "混合办公"},
			"加班文化":  {"加班", "overtime", "996", "工时", "下班"},
			"AI 工具": {"ai", "人工智能", "大模型", "llm", "copilot", "生成式"},
			"薪酬福利":  {"薪酬", "工资", "薪资", "salary", "compensation", "奖金", "bonus", "调薪"},
			"职业发展":  {"晋升", "promotion", "成长", "career", "培训", "training", "onboarding", "入职", "融入"},
			"团队协作":  {"协作", "collaboration", "沟通", "communication", "会议", "meeting", "碰撞"},
		},
		positiveCues: []string{
			"支持", "赞同", "喜欢", "效率明显更高", "效率更高", "更专注", "灵活", "提升", "满意", "帮助很大", "有帮助", "减少猜忌", "透明",
			"support", "in favor", "prefer", "love", "great", "improve", "flexible", "productive", "builds trust", "big supporter", "here to stay",
		},
		negativeCues: []string{
			"反对", "不喜欢", "担忧", "担心", "效率下降", "更差", "下降", "不满", "焦虑", "很难", "变少", "代价", "不舒服", "仓促",
			"against", "oppose", "dislike", "concern", "concerned", "worried", "worry", "worse", "hurt", "decline", "red flag", "unacceptable", "weakness", "self-study",
		},
	}
	a.aliasToCanon = map[string]string{}
	for _, group := range a.synonymGroups {
		canon := group[0]
		for _, alias := range group {
			a.aliasToCanon[strings.ToLower(alias)] = canon
		}
	}
	return a
}

// normalize folds case and strips punctuation/spaces for exact dedupe hashing.
func normalize(text string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(text) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func textHash(text string) string {
	sum := sha1.Sum([]byte(normalize(text)))
	return hex.EncodeToString(sum[:8])
}

// containsKeyword matches CJK keywords by substring, but requires word
// boundaries for ASCII keywords so "ai" does not match "against".
func containsKeyword(lower, kw string) bool {
	if kw == "" {
		return false
	}
	ascii := true
	for _, r := range kw {
		if r > unicode.MaxASCII {
			ascii = false
			break
		}
	}
	if !ascii {
		return strings.Contains(lower, kw)
	}
	start := 0
	for {
		i := strings.Index(lower[start:], kw)
		if i < 0 {
			return false
		}
		i += start
		beforeOK := i == 0 || !isASCIILetter(rune(lower[i-1]))
		end := i + len(kw)
		afterOK := end >= len(lower) || !isASCIILetter(rune(lower[end]))
		if beforeOK && afterOK {
			return true
		}
		start = i + 1
	}
}

func isASCIILetter(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}

// concepts returns the canonical synonym-group keys present in text.
func (a *Analyzer) concepts(text string) []string {
	lower := strings.ToLower(text)
	set := map[string]bool{}
	for alias, canon := range a.aliasToCanon {
		if containsKeyword(lower, alias) {
			set[canon] = true
		}
	}
	out := make([]string, 0, len(set))
	for c := range set {
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}

// topics classifies a segment into zero or more topics via the keyword lexicon.
func (a *Analyzer) topics(text string) []string {
	lower := strings.ToLower(text)
	var out []string
	for topic, keywords := range a.topicLexicon {
		for _, kw := range keywords {
			if containsKeyword(lower, strings.ToLower(kw)) {
				out = append(out, topic)
				break
			}
		}
	}
	sort.Strings(out)
	return out
}

// stance detects polarity: support / oppose / mixed / neutral.
func (a *Analyzer) stance(text string) string {
	lower := strings.ToLower(text)
	if strings.Contains(lower, "无所谓") {
		return "neutral"
	}
	pos, neg := 0, 0
	for _, cue := range a.positiveCues {
		if containsKeyword(lower, cue) {
			pos++
		}
	}
	for _, cue := range a.negativeCues {
		if containsKeyword(lower, cue) {
			neg++
		}
	}
	switch {
	case pos > 0 && neg > 0:
		return "mixed"
	case pos > 0:
		return "support"
	case neg > 0:
		return "oppose"
	default:
		return "neutral"
	}
}

// conceptSignature merges cross-language paraphrases: same concept set + stance
// collapses into one viewpoint cluster.
func (a *Analyzer) conceptSignature(text string) string {
	concepts := a.concepts(text)
	if len(concepts) == 0 {
		return ""
	}
	return strings.Join(concepts, "|") + "#" + a.stance(text)
}

// expandQuery maps query terms through the synonym map so a Chinese query also
// matches English segments and vice versa.
func (a *Analyzer) expandQuery(query string) []string {
	lower := strings.ToLower(query)
	terms := map[string]bool{}
	for _, tok := range strings.FieldsFunc(lower, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsPunct(r)
	}) {
		if tok == "" {
			continue
		}
		terms[tok] = true
		if canon, ok := a.aliasToCanon[tok]; ok {
			for _, group := range a.synonymGroups {
				if group[0] == canon {
					for _, alias := range group {
						terms[strings.ToLower(alias)] = true
					}
				}
			}
		}
	}
	// Whole-phrase alias match, e.g. query "remote work".
	for alias := range a.aliasToCanon {
		if strings.Contains(lower, alias) {
			canon := a.aliasToCanon[alias]
			for _, group := range a.synonymGroups {
				if group[0] == canon {
					for _, al := range group {
						terms[strings.ToLower(al)] = true
					}
				}
			}
		}
	}
	out := make([]string, 0, len(terms))
	for t := range terms {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

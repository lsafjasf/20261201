package main

import (
	"strings"
	"unicode"
)

// 相似度阈值：达到该分数视为“重复候选”，低于阈值仅作提示。
const (
	DuplicateThreshold = 0.6
	HintFloor          = 0.2
)

type Match struct {
	IssueID    string  `json:"issueId"`
	Title      string  `json:"title"`
	Score      float64 `json:"score"`
	Level      string  `json:"level"` // "candidate"（达到阈值）或 "hint"（低于阈值，仅提示）
	OpenCommit bool    `json:"openCommit"`
}

// mockSimilarity 是本地 mock 模型：对文本做 CJK 二元组 + 拉丁词元的 Jaccard 相似度。
func mockSimilarity(a, b string) float64 {
	ta := tokenSet(a)
	tb := tokenSet(b)
	if len(ta) == 0 || len(tb) == 0 {
		return 0
	}
	inter := 0
	for t := range ta {
		if tb[t] {
			inter++
		}
	}
	union := len(ta) + len(tb) - inter
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

func tokenSet(s string) map[string]bool {
	s = strings.ToLower(s)
	out := map[string]bool{}
	var latin []rune
	flush := func() {
		if len(latin) > 0 {
			out[string(latin)] = true
			latin = latin[:0]
		}
	}
	var prevCJK rune
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Han, r):
			flush()
			out[string(r)] = true
			if prevCJK != 0 {
				out[string([]rune{prevCJK, r})] = true
			}
			prevCJK = r
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			prevCJK = 0
			latin = append(latin, r)
		default:
			prevCJK = 0
			flush()
		}
	}
	flush()
	return out
}

func issueText(i *Issue) string {
	var sb strings.Builder
	sb.WriteString(i.Title)
	for _, m := range i.Messages {
		sb.WriteString(" ")
		sb.WriteString(m.Text)
	}
	for _, c := range i.Commitments {
		sb.WriteString(" ")
		sb.WriteString(c.Text)
	}
	return sb.String()
}

// findMatches 按客户、产品匹配历史对话，并结合未解决承诺打分。
func findMatches(newIssue *Issue, history []*Issue) []Match {
	text := issueText(newIssue)
	var out []Match
	for _, h := range history {
		if h.ID == newIssue.ID || h.MergedInto != "" {
			continue
		}
		if h.Customer != newIssue.Customer || h.Product != newIssue.Product {
			continue
		}
		if h.Status != "open" && !h.HasUnresolvedCommitments() {
			continue
		}
		score := mockSimilarity(text, issueText(h))
		if h.HasUnresolvedCommitments() {
			score += 0.1 // 存在未解决承诺的历史对话加权
			if score > 1 {
				score = 1
			}
		}
		if score < HintFloor {
			continue
		}
		level := "hint"
		if score >= DuplicateThreshold {
			level = "candidate"
		}
		out = append(out, Match{
			IssueID:    h.ID,
			Title:      h.Title,
			Score:      float64(int(score*1000)) / 1000,
			Level:      level,
			OpenCommit: h.HasUnresolvedCommitments(),
		})
	}
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j].Score > out[i].Score {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

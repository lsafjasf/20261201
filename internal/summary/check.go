package summary

import (
	"math"
	"strings"
	"time"

	"summaryapp/internal/model"
)

func nowUTC() string {
	return time.Now().UTC().Format(time.RFC3339)
}

// terms 抽取英文单词与中文二元组，作为事实匹配的最小语义词条。
func terms(text string) map[string]bool {
	set := map[string]bool{}
	text = stripCitations(text)
	text = strings.ToLower(text)
	var latin strings.Builder
	flushLatin := func() {
		if latin.Len() >= 2 {
			set[latin.String()] = true
		}
		latin.Reset()
	}
	runes := []rune(text)
	var han []rune
	flushHan := func() {
		for k := 0; k+1 < len(han); k++ {
			set[string(han[k:k+2])] = true
		}
		set[string(han[len(han)-1])] = true
		han = nil
	}
	for _, r := range runes {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			latin.WriteRune(r)
		default:
			flushLatin()
			if r >= 0x4e00 && r <= 0x9fff {
				han = append(han, r)
			} else {
				if len(han) > 0 {
					flushHan()
				}
			}
		}
	}
	flushLatin()
	if len(han) > 0 {
		flushHan()
	}
	return set
}

// numbersIn 提取文本中的数字（排除引用标记内的编号）。
func numbersIn(text string) []string {
	var nums []string
	var cur strings.Builder
	depth := 0
	flush := func() {
		if cur.Len() > 0 {
			nums = append(nums, cur.String())
			cur.Reset()
		}
	}
	for _, r := range text {
		if r == '[' {
			depth++
			flush()
			continue
		}
		if r == ']' && depth > 0 {
			depth--
			continue
		}
		if depth > 0 {
			continue
		}
		if r >= '0' && r <= '9' {
			cur.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	return nums
}

// claims 把摘要拆为待核查声明：要点列表按行，普通文本按句。
func claims(content string) []string {
	var out []string
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		line = strings.TrimPrefix(line, "-")
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		for _, s := range splitSentences(line) {
			if strings.TrimSpace(stripCitations(s)) == "" {
				continue
			}
			out = append(out, s)
		}
	}
	return out
}

// CheckFact 对摘要做事实核查：词条覆盖率 + 数字冲突检测。
func CheckFact(body, summary string) model.FactCheck {
	bodyTerms := terms(body)
	bodyNums := map[string]bool{}
	for _, n := range numbersIn(body) {
		bodyNums[n] = true
	}

	result := model.FactCheck{CheckedAt: nowUTC(), Issues: []model.FactIssue{}}
	claimList := claims(summary)
	result.ClaimCount = len(claimList)
	if len(claimList) == 0 {
		result.Status = model.FactPartial
		return result
	}

	totalRatio := 0.0
	conflictCount := 0
	for _, claim := range claimList {
		claimTerms := terms(claim)
		if len(claimTerms) == 0 {
			continue
		}
		ratio := termOverlap(claimTerms, bodyTerms)
		totalRatio += ratio

		for _, n := range numbersIn(claim) {
			if !bodyNums[n] {
				conflictCount++
				result.Issues = append(result.Issues, model.FactIssue{
					Text:   claim,
					Reason: "数字 " + n + " 未在正文中出现，可能与来源冲突",
				})
				break
			}
		}
		if ratio < 0.72 {
			result.Issues = append(result.Issues, model.FactIssue{
				Text:   claim,
				Reason: "仅部分词条能在正文中找到依据，存在无来源表述",
			})
		}
	}

	result.Score = round2(totalRatio / float64(len(claimList)))
	switch {
	case conflictCount > 0:
		result.Status = model.FactConflict
	case result.Score >= 0.8:
		result.Status = model.FactOK
	default:
		result.Status = model.FactPartial
	}
	return result
}

// CheckCoverage 计算摘要对正文引用标记的覆盖情况。
func CheckCoverage(body, summary string) model.CitationCoverage {
	all := citationsIn(body)
	allSet := map[int]bool{}
	for _, id := range all {
		allSet[id] = true
	}
	used := citationsIn(summary)
	usedSet := map[int]bool{}
	covered := 0
	for _, id := range used {
		if allSet[id] && !usedSet[id] {
			usedSet[id] = true
			covered++
		}
	}
	missingIDs := make([]int, 0)
	for _, id := range all {
		if !usedSet[id] {
			missingIDs = append(missingIDs, id)
		}
	}
	ratio := 0.0
	if len(all) > 0 {
		ratio = round2(float64(covered) / float64(len(all)))
	}
	return model.CitationCoverage{
		CitationsUsed: len(used),
		CitationsAll:  len(all),
		Covered:       covered,
		Missing:       len(missingIDs),
		Ratio:         ratio,
		MissingIDs:    missingIDs,
		CheckedAt:     nowUTC(),
	}
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

// termOverlap 计算声明词条在来源词条中的覆盖率；
// 二元组未命中时回退比较单字，避免正常摘录被误判为无依据。
func termOverlap(claimTerms, bodyTerms map[string]bool) float64 {
	hit := 0
	for term := range claimTerms {
		if bodyTerms[term] {
			hit++
			continue
		}
		runes := []rune(term)
		if len(runes) == 2 {
			if bodyTerms[string(runes[0])] && bodyTerms[string(runes[1])] {
				hit++
			}
		}
	}
	return float64(hit) / float64(len(claimTerms))
}

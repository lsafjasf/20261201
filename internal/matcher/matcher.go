package matcher

import (
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

type Result struct {
	Relation     string
	Score        float64
	Evidence     string
	MatchedTerms []string
}

type number struct {
	Value float64
	Raw   string
}

var (
	numberPattern      = regexp.MustCompile(`\d[\d,]*(?:\.\d+)?`)
	placeholderPattern = regexp.MustCompile(`\{\{[^}]+\}\}`)
)

// Analyze is the deterministic local stand-in for an evidence alignment model.
// It selects the closest source sentence and classifies the relation.
func Analyze(claim string, paragraphs []string) Result {
	cleanClaim := normalize(placeholderPattern.ReplaceAllString(claim, " "))
	claimTokens := tokenize(cleanClaim)
	claimNumbers := meaningfulNumbers(cleanClaim)

	bestScore := 0.0
	bestSentence := ""
	bestTerms := []string(nil)

	for _, paragraph := range paragraphs {
		for _, sentence := range sentences(paragraph) {
			tokens := tokenize(sentence)
			score, terms := overlapScore(claimTokens, tokens)
			if len(claimNumbers) > 0 {
				sentenceNumbers := meaningfulNumbers(sentence)
				if numbersCompatible(claimNumbers, sentenceNumbers) {
					score += 0.12
				} else if len(sentenceNumbers) > 0 {
					score -= numericMismatch(sentenceNumbers, claimNumbers)
				}
			}
			if score > bestScore {
				bestScore = score
				bestSentence = sentence
				bestTerms = terms
			}
		}
	}

	if bestScore > 1 {
		bestScore = 1
	}

	if bestSentence == "" || bestScore < 0.16 {
		return Result{
			Relation:     "weak",
			Score:        round(bestScore),
			Evidence:     bestSentence,
			MatchedTerms: []string{},
		}
	}

	sourceNumbers := meaningfulNumbers(bestSentence)
	relation := "support"
	if hasConflictCue(bestSentence) || numbersConflict(claimNumbers, sourceNumbers) {
		relation = "conflict"
	}
	if bestScore < 0.25 && relation == "support" {
		relation = "weak"
	}

	return Result{
		Relation:     relation,
		Score:        round(bestScore),
		Evidence:     bestSentence,
		MatchedTerms: bestTerms,
	}
}

func sentences(text string) []string {
	var result []string
	start := 0
	runes := []rune(strings.TrimSpace(text))
	for i, r := range runes {
		if r != '。' && r != '！' && r != '？' && r != '!' && r != '?' && r != ';' && r != '；' {
			continue
		}
		part := strings.TrimSpace(string(runes[start : i+1]))
		if part != "" {
			result = append(result, part)
		}
		start = i + 1
	}
	if tail := strings.TrimSpace(string(runes[start:])); tail != "" {
		result = append(result, tail)
	}
	return result
}

func normalize(text string) string {
	return strings.ToLower(strings.Join(strings.Fields(text), " "))
}

func tokenize(text string) map[string]bool {
	tokens := make(map[string]bool)
	runes := []rune(normalize(text))
	for i := 0; i < len(runes); {
		r := runes[i]
		if isCJK(r) {
			start := i
			for i < len(runes) && isCJK(runes[i]) {
				i++
			}
			part := runes[start:i]
			if len(part) == 1 {
				tokens[string(part)] = true
			}
			for j := 0; j+1 < len(part); j++ {
				tokens[string(part[j:j+2])] = true
			}
			continue
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			start := i
			for i < len(runes) && (unicode.IsLetter(runes[i]) || unicode.IsDigit(runes[i])) {
				i++
			}
			word := strings.Trim(string(runes[start:i]), " ")
			if len([]rune(word)) >= 2 {
				tokens[word] = true
			}
			continue
		}
		i++
	}
	return tokens
}

func overlapScore(claim, evidence map[string]bool) (float64, []string) {
	if len(claim) == 0 || len(evidence) == 0 {
		return 0, nil
	}
	matched := make([]string, 0)
	for token := range claim {
		if evidence[token] {
			matched = append(matched, token)
		}
	}
	sort.Slice(matched, func(i, j int) bool {
		if len([]rune(matched[i])) == len([]rune(matched[j])) {
			return matched[i] < matched[j]
		}
		return len([]rune(matched[i])) > len([]rune(matched[j]))
	})
	if len(matched) > 10 {
		matched = matched[:10]
	}
	claimCoverage := float64(len(matched)) / float64(len(claim))
	evidenceCoverage := 0.0
	for _, token := range matched {
		if evidence[token] {
			evidenceCoverage += 1 / float64(len(evidence))
		}
	}
	return 0.82*claimCoverage + 0.18*evidenceCoverage, matched
}

func meaningfulNumbers(text string) []number {
	raw := numberPattern.FindAllString(text, -1)
	result := make([]number, 0, len(raw))
	for _, value := range raw {
		clean := strings.ReplaceAll(value, ",", "")
		parsed, err := strconv.ParseFloat(clean, 64)
		if err != nil {
			continue
		}
		if parsed >= 1900 && parsed <= 2100 && !strings.Contains(value, ".") {
			continue
		}
		result = append(result, number{Value: parsed, Raw: value})
	}
	return result
}

func numbersCompatible(left, right []number) bool {
	for _, a := range left {
		for _, b := range right {
			if closeEnough(a.Value, b.Value) {
				return true
			}
		}
	}
	return false
}

func numbersConflict(left, right []number) bool {
	if len(left) == 0 || len(right) == 0 || numbersCompatible(left, right) {
		return false
	}
	for _, a := range left {
		for _, b := range right {
			if a.Value > 0 && b.Value > 0 && math.Abs(a.Value-b.Value)/math.Max(a.Value, b.Value) > 0.06 {
				return true
			}
		}
	}
	return false
}

func numericMismatch(source, claim []number) float64 {
	best := 1.0
	for _, a := range source {
		for _, b := range claim {
			largest := math.Max(math.Abs(a.Value), math.Abs(b.Value))
			if largest == 0 {
				continue
			}
			difference := math.Abs(a.Value-b.Value) / largest
			if difference < best {
				best = difference
			}
		}
	}
	return math.Min(0.13, best*0.15)
}

func closeEnough(a, b float64) bool {
	if a == b {
		return true
	}
	largest := math.Max(math.Abs(a), math.Abs(b))
	return largest > 0 && math.Abs(a-b)/largest <= 0.05
}

func hasConflictCue(text string) bool {
	for _, cue := range []string{"并非", "不实", "错误", "修正为", "下调至", "低于此前", "not true", "incorrect"} {
		if strings.Contains(strings.ToLower(text), cue) {
			return true
		}
	}
	return false
}

func isCJK(r rune) bool {
	return unicode.Is(unicode.Han, r)
}

func round(value float64) float64 {
	return math.Round(value*100) / 100
}

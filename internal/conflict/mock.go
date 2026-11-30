package conflict

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// MockModel is a deliberately local, deterministic topic comparator. It only
// proposes pairs; authority, timestamps and the final decision stay human-owned.
type MockModel struct{}

type Candidate struct {
	LeftDocID  string
	RightDocID string
	Topic      string
	Confidence int
	Reason     string
}

var (
	numberPattern = regexp.MustCompile(`\d+(?:\.\d+)?`)
	unitPattern   = regexp.MustCompile(`(?:元|天|日|小时|月|周|年|个工作日|%)`)
)

func (MockModel) Scan(documents []Document) []Candidate {
	groups := make(map[string][]Document)
	for _, doc := range documents {
		key := normalizeTopic(doc.Topic)
		if key == "" {
			continue
		}
		groups[key] = append(groups[key], doc)
	}

	candidates := make([]Candidate, 0)
	for _, docs := range groups {
		sort.Slice(docs, func(i, j int) bool { return docs[i].ID < docs[j].ID })
		for i := 0; i < len(docs); i++ {
			for j := i + 1; j < len(docs); j++ {
				left, right := docs[i], docs[j]
				if normalizeClaim(left.Text) == normalizeClaim(right.Text) {
					continue
				}
				similarity := claimSimilarity(left.Text, right.Text)
				leftNumbers, leftUnits := factSignals(left.Text)
				rightNumbers, rightUnits := factSignals(right.Text)
				confidence := 58 + int((1-similarity)*26)
				if leftNumbers != rightNumbers && leftNumbers != "" && rightNumbers != "" {
					confidence += 8
				}
				if leftUnits != rightUnits {
					confidence += 5
				}
				if containsAny(left.Text, "不得", "禁止", "仅", "必须") != containsAny(right.Text, "不得", "禁止", "仅", "必须") {
					confidence += 4
				}
				if confidence > 96 {
					confidence = 96
				}
				if confidence < 55 {
					confidence = 55
				}
				candidates = append(candidates, Candidate{
					LeftDocID: left.ID, RightDocID: right.ID, Topic: left.Topic,
					Confidence: confidence, Reason: mockReason(left.Topic, left.Text, right.Text),
				})
			}
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].Topic == candidates[j].Topic {
			return candidates[i].LeftDocID < candidates[j].LeftDocID
		}
		return candidates[i].Topic < candidates[j].Topic
	})
	return candidates
}

func mockReason(topic, left, right string) string {
	leftNumbers, leftUnits := factSignals(left)
	rightNumbers, rightUnits := factSignals(right)
	if leftNumbers != "" && rightNumbers != "" && leftNumbers != rightNumbers {
		unit := "数值"
		if leftUnits != "" || rightUnits != "" {
			unit = strings.TrimSpace(leftUnits + rightUnits)
		}
		return fmt.Sprintf("同一主题「%s」下出现不同%s口径（%s / %s），仅标记待核。", topic, unit, leftNumbers, rightNumbers)
	}
	if containsAny(left, "每周", "每月", "每自然月", "每季度", "每年") != containsAny(right, "每周", "每月", "每自然月", "每季度", "每年") {
		return fmt.Sprintf("同一主题「%s」下出现不同周期口径，双方原文均需人工确认。", topic)
	}
	return fmt.Sprintf("同一主题「%s」下存在表述差异，系统仅完成主题配对，不作事实裁决。", topic)
}

func factSignals(text string) (string, string) {
	numbers := numberPattern.FindAllString(text, -1)
	units := unitPattern.FindAllString(text, -1)
	sort.Strings(numbers)
	sort.Strings(units)
	return strings.Join(numbers, ","), strings.Join(units, ",")
}

func containsAny(text string, terms ...string) bool {
	for _, term := range terms {
		if strings.Contains(text, term) {
			return true
		}
	}
	return false
}

func normalizeTopic(topic string) string {
	topic = strings.ToLower(strings.TrimSpace(topic))
	topic = strings.ReplaceAll(topic, " ", "")
	topic = strings.ReplaceAll(topic, "　", "")
	return strings.Trim(topic, "，。：:;；")
}

func normalizeClaim(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.IsPunct(r) {
			return -1
		}
		return unicode.ToLower(r)
	}, text)
}

func claimSimilarity(left, right string) float64 {
	leftGrams := runeBigrams(normalizeClaim(left))
	rightGrams := runeBigrams(normalizeClaim(right))
	if len(leftGrams) == 0 || len(rightGrams) == 0 {
		return 0
	}
	shared := 0
	union := make(map[string]struct{}, len(leftGrams)+len(rightGrams))
	for gram := range leftGrams {
		union[gram] = struct{}{}
		if _, ok := rightGrams[gram]; ok {
			shared++
		}
	}
	for gram := range rightGrams {
		union[gram] = struct{}{}
	}
	return float64(shared) / float64(len(union))
}

func runeBigrams(text string) map[string]struct{} {
	runes := []rune(text)
	grams := make(map[string]struct{}, len(runes))
	if len(runes) < 2 {
		for _, r := range runes {
			grams[string(r)] = struct{}{}
		}
		return grams
	}
	for i := 0; i < len(runes)-1; i++ {
		grams[string(runes[i:i+2])] = struct{}{}
	}
	return grams
}

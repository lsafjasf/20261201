package suggest

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

type bodyAnalysis struct {
	Topic    string
	Action   string
	Deadline string
	Keywords []string
	ToLabel  string
}

// MockModel is a deterministic local stand-in for a subject-writing model.
// It never makes network calls, which keeps local development and tests stable.
type MockModel struct{}

func (MockModel) Candidates(input Input, analysis bodyAnalysis) []rawCandidate {
	topic := analysis.Topic
	action := analysis.Action
	deadline := analysis.Deadline
	raw := []rawCandidate{
		{Subject: topic + action, Sources: []string{"body"}},
		{Subject: "关于" + topic + "的" + action + "说明", Sources: []string{"body"}},
	}
	if deadline != "" {
		raw = append(raw,
			rawCandidate{Subject: topic + "｜" + deadline + "前" + action, Sources: []string{"body"}},
			rawCandidate{Subject: "【" + action + "】" + topic + "（" + deadline + "前）", Sources: []string{"body"}},
		)
	}
	if analysis.ToLabel != "" {
		raw = append(raw, rawCandidate{
			Subject: analysis.ToLabel + "：" + topic + action,
			Sources: []string{"body", "recipient"},
		})
	}

	bodyTokens := tokenSet(input.Body)
	for _, item := range input.History {
		subject := clean(item.Subject)
		if subject == "" || keywordOverlap(tokenSet(subject), bodyTokens) == 0 {
			continue
		}
		raw = append(raw, rawCandidate{Subject: subject, Sources: []string{"history"}})
	}

	if len(raw) < 5 {
		raw = append(raw, rawCandidate{Subject: "关于" + topic + "的沟通", Sources: []string{"body"}})
	}
	return raw
}

func Generate(input Input, history []HistoryItem) Result {
	input.History = history
	topic := primaryTopic(input.Body)
	analysis := bodyAnalysis{
		Topic:    topic,
		Action:   firstAction(input.Body),
		Deadline: firstDeadline(input.Body),
		Keywords: sortedTokens(tokenSet(input.Body)),
		ToLabel:  recipientLabel(input.To),
	}

	raw := (MockModel{}).Candidates(input, analysis)
	filtered := make([]Filtered, 0)
	cleanRaw := make([]rawCandidate, 0, len(raw))
	for _, candidate := range raw {
		if reason := recipientConflict(candidate.Subject, input, history); reason != "" {
			filtered = append(filtered, Filtered{Subject: clean(candidate.Subject), Reason: reason})
			continue
		}
		candidate.Subject = clean(candidate.Subject)
		if candidate.Subject != "" {
			cleanRaw = append(cleanRaw, candidate)
		}
	}

	merged := mergeCandidates(cleanRaw)
	bodyTokens := tokenSet(input.Body)
	for i := range merged {
		scoreCandidate(&merged[i], bodyTokens, input)
	}
	sort.SliceStable(merged, func(i, j int) bool {
		if merged[i].Completeness != merged[j].Completeness {
			return merged[i].Completeness > merged[j].Completeness
		}
		if merged[i].LengthScore != merged[j].LengthScore {
			return merged[i].LengthScore > merged[j].LengthScore
		}
		return merged[i].CharCount < merged[j].CharCount
	})
	for i := range merged {
		merged[i].ID = fmt.Sprintf("topic-%02d", i+1)
	}

	return Result{
		Candidates: merged,
		Filtered:   filtered,
		Context: Context{
			RecipientCount: len(input.To) + len(input.Cc),
			HistoryCount:   len(history),
			BodyKeywords:   analysis.Keywords,
			Deadline:       analysis.Deadline,
			Action:         analysis.Action,
		},
		Model:       "local-mock",
		GeneratedAt: time.Now().UTC(),
	}
}

func mergeCandidates(raw []rawCandidate) []Candidate {
	byKey := make(map[string]*Candidate)
	order := make([]string, 0, len(raw))
	for _, item := range raw {
		key := canonical(item.Subject)
		if key == "" {
			continue
		}
		if existing, ok := byKey[key]; ok {
			existing.MergedCount++
			if !sameString(existing.Subject, item.Subject) {
				existing.Variants = appendUnique(existing.Variants, item.Subject)
			}
			existing.Sources = appendUniqueList(existing.Sources, item.Sources)
			continue
		}
		candidate := &Candidate{
			Subject:     item.Subject,
			Sources:     appendUniqueList(nil, item.Sources),
			MergedCount: 1,
			Variants:    []string{},
		}
		byKey[key] = candidate
		order = append(order, key)
	}

	result := make([]Candidate, 0, len(order))
	for _, key := range order {
		result = append(result, *byKey[key])
	}
	return result
}

func scoreCandidate(candidate *Candidate, bodyTokens map[string]bool, input Input) {
	candidate.CharCount = runeLen(candidate.Subject)
	candidate.Keywords = sortedTokens(tokenSet(candidate.Subject))
	candidate.HasAction = containsAny(candidate.Subject, actionTerms)
	candidate.HasDeadline = dateToken.MatchString(candidate.Subject)
	candidate.AddressesPeople = recipientLabel(input.To) != "" && strings.Contains(candidate.Subject, recipientLabel(input.To))

	coverage := 0.0
	if len(bodyTokens) > 0 {
		covered := 0
		for token := range bodyTokens {
			if strings.Contains(strings.ToLower(candidate.Subject), strings.ToLower(token)) {
				covered++
			}
		}
		coverage = float64(covered) / float64(len(bodyTokens))
	}

	score := 44 + int(coverage*30) + len(candidate.Sources)*7 + candidate.MergedCount*2
	if candidate.HasDeadline {
		score += 8
	}
	if candidate.HasAction {
		score += 6
	}
	if candidate.AddressesPeople {
		score += 4
	}
	if score > 98 {
		score = 98
	}
	if score < 42 {
		score = 42
	}
	candidate.Completeness = score

	diff := candidate.CharCount - 24
	if diff < 0 {
		diff = -diff
	}
	candidate.LengthScore = 100 - diff*4
	if candidate.LengthScore < 20 {
		candidate.LengthScore = 20
	}
}

func recipientConflict(subject string, input Input, history []HistoryItem) string {
	names := make(map[string]bool)
	current := make(map[string]bool)
	for _, person := range input.To {
		if person.Name != "" {
			names[person.Name] = true
			current[person.Name] = true
		}
	}
	for _, person := range input.Cc {
		if person.Name != "" {
			names[person.Name] = true
			current[person.Name] = true
		}
	}
	for _, item := range history {
		for _, person := range item.To {
			if person.Name != "" {
				names[person.Name] = true
			}
		}
	}

	referenced := make([]string, 0)
	for name := range names {
		if strings.Contains(subject, name) {
			referenced = append(referenced, name)
		}
	}
	for _, name := range referenced {
		if !current[name] {
			return "主题中出现了非当前收件人“" + name + "”"
		}
	}

	if len(input.To) > 1 && len(referenced) == 1 {
		name := referenced[0]
		if strings.HasPrefix(subject, name+"：") || strings.HasPrefix(subject, name+":") ||
			strings.HasPrefix(subject, "给"+name) || strings.HasPrefix(subject, "致"+name) {
			return "多位收件人时只单独称呼了“" + name + "”"
		}
	}
	return ""
}

func keywordOverlap(left, right map[string]bool) int {
	count := 0
	for token := range left {
		if right[token] {
			count++
		}
	}
	return count
}

func containsAny(value string, terms []string) bool {
	for _, term := range terms {
		if strings.Contains(value, term) {
			return true
		}
	}
	return false
}

func appendUnique(values []string, value string) []string {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}

func appendUniqueList(values []string, extra []string) []string {
	for _, value := range extra {
		values = appendUnique(values, value)
	}
	return values
}

func sameString(left, right string) bool {
	return strings.TrimSpace(left) == strings.TrimSpace(right)
}

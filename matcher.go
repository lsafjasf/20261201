package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	mockProvider = "local-mock"
	mockModel    = "objection-match-v1"
)

func analyzeMessage(message string, scenarios []Scenario, knowledge []KnowledgeEntry) MockTrace {
	lower := strings.ToLower(message)
	seen := make(map[string]bool)
	keywords := make([]string, 0)

	addKeyword := func(word string) {
		word = strings.TrimSpace(word)
		if word == "" || seen[word] {
			return
		}
		if strings.Contains(lower, strings.ToLower(word)) {
			seen[word] = true
			keywords = append(keywords, word)
		}
	}

	for _, scenario := range scenarios {
		for _, keyword := range scenario.Keywords {
			addKeyword(keyword)
		}
	}
	for _, entry := range knowledge {
		for _, keyword := range entry.Keywords {
			addKeyword(keyword)
		}
	}
	sort.SliceStable(keywords, func(i, j int) bool {
		return len([]rune(keywords[i])) > len([]rune(keywords[j]))
	})

	sentiment := "neutral"
	for _, word := range []string{"投诉", "差评", "骗", "生气", "不满意", "太差", "退钱"} {
		if strings.Contains(lower, word) {
			sentiment = "negative"
			break
		}
	}
	for _, word := range []string{"急", "马上", "尽快", "今天"} {
		if strings.Contains(lower, word) {
			if sentiment == "neutral" {
				sentiment = "urgent"
			}
			break
		}
	}

	scenarioScores := make(map[string]int)
	for _, scenario := range scenarios {
		for _, keyword := range scenario.Keywords {
			if strings.Contains(lower, strings.ToLower(keyword)) {
				scenarioScores[scenario.ID]++
			}
		}
	}
	sort.SliceStable(scenarios, func(i, j int) bool {
		if scenarioScores[scenarios[i].ID] == scenarioScores[scenarios[j].ID] {
			return scenarios[i].Order < scenarios[j].Order
		}
		return scenarioScores[scenarios[i].ID] > scenarioScores[scenarios[j].ID]
	})

	order := make([]string, 0, len(scenarios))
	names := make([]string, 0, 2)
	for _, scenario := range scenarios {
		order = append(order, scenario.ID)
		if scenarioScores[scenario.ID] > 0 && len(names) < 2 {
			names = append(names, scenario.Name)
		}
	}

	summary := "未识别到明确的场景关键词，请补充客户原话。"
	if len(keywords) > 0 {
		summary = fmt.Sprintf("本地 Mock 识别到 %d 个关键词，优先检索「%s」场景。",
			len(keywords), strings.Join(names, "、"))
	}

	return MockTrace{
		Provider:      mockProvider,
		Model:         mockModel,
		Intent:        "客户异议 / 政策咨询",
		Sentiment:     sentiment,
		Keywords:      keywords,
		ScenarioOrder: order,
		Summary:       summary,
	}
}

func matchKnowledge(message string, scenarios []Scenario, knowledge []KnowledgeEntry, now time.Time) MatchResult {
	scenarioCopy := append([]Scenario(nil), scenarios...)
	trace := analyzeMessage(message, scenarioCopy, knowledge)
	scenarioRank := make(map[string]int, len(trace.ScenarioOrder))
	scenarioScore := make(map[string]int)
	for i, id := range trace.ScenarioOrder {
		scenarioRank[id] = i
	}

	entryScores := make(map[string]int, len(knowledge))
	entryReasons := make(map[string][]string, len(knowledge))
	matchedQuestions := make(map[string]bool)
	messageBigrams := makeBigrams(message)

	for _, entry := range knowledge {
		if entry.Status != "published" {
			continue
		}
		score, reasons := scoreEntry(message, messageBigrams, entry, scenarioCopy)
		entryScores[entry.ID] = score
		entryReasons[entry.ID] = reasons
		if score > 0 {
			matchedQuestions[entry.QuestionID] = true
		}
	}

	byScenario := make(map[string][]ResultGroup)
	for questionID := range matchedQuestions {
		entries := make([]MatchedResponse, 0, 2)
		groupScore := 0
		scenarioID := ""
		question := ""
		for _, entry := range knowledge {
			if entry.QuestionID != questionID || entry.Status != "published" {
				continue
			}
			scenarioID = entry.ScenarioID
			question = entry.Question
			entries = append(entries, MatchedResponse{
				KnowledgeEntry: entry,
				Score:          entryScores[entry.ID],
				MatchReason:    entryReasons[entry.ID],
			})
			if entryScores[entry.ID] > groupScore {
				groupScore = entryScores[entry.ID]
			}
		}
		if len(entries) == 0 {
			continue
		}
		sort.SliceStable(entries, func(i, j int) bool {
			if compareVersions(entries[i].PolicyVersion, entries[j].PolicyVersion) != 0 {
				return compareVersions(entries[i].PolicyVersion, entries[j].PolicyVersion) > 0
			}
			return entries[i].UpdatedAt.After(entries[j].UpdatedAt)
		})
		byScenario[scenarioID] = append(byScenario[scenarioID], ResultGroup{
			QuestionID: questionID,
			Question:   question,
			Conflict:   distinctVersionCount(entries) > 1,
			Score:      groupScore,
			Responses:  entries,
		})
	}

	result := MatchResult{Model: trace, MatchedAt: now}
	for scenarioID, groups := range byScenario {
		sort.SliceStable(groups, func(i, j int) bool {
			if groups[i].Score == groups[j].Score {
				return groups[i].Question < groups[j].Question
			}
			return groups[i].Score > groups[j].Score
		})
		score := 0
		for _, group := range groups {
			score += group.Score
			result.ResultCount += len(group.Responses)
			if group.Conflict {
				result.ConflictCount++
			}
		}
		var scenario Scenario
		for _, item := range scenarioCopy {
			if item.ID == scenarioID {
				scenario = item
				break
			}
		}
		scenarioScore[scenarioID] = score
		result.Scenarios = append(result.Scenarios, ScenarioResults{
			Scenario: scenario,
			Score:    score,
			Groups:   groups,
		})
	}

	sort.SliceStable(result.Scenarios, func(i, j int) bool {
		if scenarioScore[result.Scenarios[i].Scenario.ID] == scenarioScore[result.Scenarios[j].Scenario.ID] {
			return scenarioRank[result.Scenarios[i].Scenario.ID] < scenarioRank[result.Scenarios[j].Scenario.ID]
		}
		return scenarioScore[result.Scenarios[i].Scenario.ID] > scenarioScore[result.Scenarios[j].Scenario.ID]
	})
	return result
}

func distinctVersionCount(entries []MatchedResponse) int {
	versions := make(map[string]bool)
	for _, entry := range entries {
		versions[entry.PolicyVersion] = true
	}
	return len(versions)
}

func scoreEntry(message string, messageBigrams map[string]bool, entry KnowledgeEntry, scenarios []Scenario) (int, []string) {
	lower := strings.ToLower(message)
	score := 0
	reasons := make([]string, 0, 4)
	for _, keyword := range entry.Keywords {
		if strings.Contains(lower, strings.ToLower(keyword)) {
			score += 7
			reasons = append(reasons, fmt.Sprintf("命中关键词「%s」", keyword))
		}
	}
	for _, scenario := range scenarios {
		if scenario.ID != entry.ScenarioID {
			continue
		}
		for _, keyword := range scenario.Keywords {
			if strings.Contains(lower, strings.ToLower(keyword)) {
				score += 2
			}
		}
	}

	common := 0
	for gram := range makeBigrams(entry.Question + entry.Summary) {
		if messageBigrams[gram] {
			common++
		}
	}
	if common > 0 {
		score += min(common, 18)
	}
	if common >= 3 {
		reasons = append(reasons, "问题表述高度相近")
	}
	if score > 0 && len(reasons) == 0 {
		reasons = append(reasons, "场景与问题语义相关")
	}
	return score, reasons
}

func makeBigrams(text string) map[string]bool {
	runes := make([]rune, 0, len(text))
	for _, r := range strings.ToLower(text) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			runes = append(runes, r)
		}
	}
	grams := make(map[string]bool)
	for i := 0; i+1 < len(runes); i++ {
		grams[string(runes[i:i+2])] = true
	}
	return grams
}

func compareVersions(a, b string) int {
	parse := func(value string) (int, int) {
		value = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(value)), "v")
		parts := strings.SplitN(value, ".", 2)
		major, _ := strconv.Atoi(parts[0])
		minor := 0
		if len(parts) == 2 {
			minor, _ = strconv.Atoi(parts[1])
		}
		return major, minor
	}
	aMajor, aMinor := parse(a)
	bMajor, bMinor := parse(b)
	if aMajor != bMajor {
		if aMajor > bMajor {
			return 1
		}
		return -1
	}
	if aMinor == bMinor {
		return 0
	}
	if aMinor > bMinor {
		return 1
	}
	return -1
}

func nextVersion(current string) string {
	current = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(current)), "v")
	parts := strings.SplitN(current, ".", 2)
	major, _ := strconv.Atoi(parts[0])
	minor := 0
	if len(parts) == 2 {
		minor, _ = strconv.Atoi(parts[1])
	}
	return fmt.Sprintf("v%d.%d", major, minor+1)
}

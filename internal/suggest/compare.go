package suggest

import (
	"fmt"
	"strings"
	"time"
)

func Compare(items []HistoryItem) Comparison {
	result := Comparison{GeneratedAt: time.Now().UTC()}
	if len(items) == 0 {
		return result
	}

	sets := make([]map[string]bool, len(items))
	counts := make(map[string]int)
	for i, item := range items {
		sets[i] = tokenSet(item.Subject)
		for token := range sets[i] {
			counts[token]++
		}
	}

	shared := make([]string, 0)
	for token, count := range counts {
		if count == len(items) {
			shared = append(shared, token)
		}
	}
	sharedSet := make(map[string]bool, len(shared))
	for _, token := range shared {
		sharedSet[token] = true
	}
	result.Shared = sortedTokens(sharedSet)

	for i, item := range items {
		unique := make(map[string]bool)
		for token := range sets[i] {
			if !sharedSet[token] {
				unique[token] = true
			}
		}
		recipients := make([]string, 0, len(item.To))
		for _, person := range item.To {
			if person.Name != "" {
				recipients = append(recipients, person.Name)
			}
		}
		result.Items = append(result.Items, ComparisonItem{
			ID:             item.ID,
			Subject:        item.Subject,
			Length:         runeLen(item.Subject),
			Recipients:     recipients,
			CreatedAt:      item.CreatedAt,
			AdoptedCount:   item.AdoptedCount,
			Keywords:       sortedTokens(sets[i]),
			UniqueKeywords: sortedTokens(unique),
		})
	}

	if len(shared) == 0 {
		result.Summary = fmt.Sprintf("%d 条主题没有完全共同的关键词，建议比较截止时间和收件对象。", len(items))
	} else {
		result.Summary = fmt.Sprintf("%d 条主题共享 %d 个关键词：%s。", len(items), len(shared), strings.Join(result.Shared, "、"))
	}
	return result
}

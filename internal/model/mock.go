package model

import (
	"sort"

	"learningpath/internal/domain"
)

// Suggestion is a mock recommendation for a delisted material.
type Suggestion struct {
	MaterialID string `json:"materialId"`
	Title      string `json:"title"`
	Score      int    `json:"score"`
	Reason     string `json:"reason"`
}

// Mock is a deterministic local stand-in for an ML recommendation model.
// It ranks online materials by overlapping tags and type similarity;
// no network calls or external services are involved.
type Mock struct{}

func New() *Mock { return &Mock{} }

// Recommend returns up to limit alternative materials for the given target.
func (m *Mock) Recommend(target domain.Material, mats map[string]domain.Material, limit int) []Suggestion {
	targetTags := map[string]bool{}
	for _, tag := range target.Tags {
		targetTags[tag] = true
	}

	var scored []Suggestion
	for _, candidate := range mats {
		if candidate.Status != domain.StatusOnline || candidate.ID == target.ID {
			continue
		}
		score := 0
		for _, tag := range candidate.Tags {
			if targetTags[tag] {
				score += 2
			}
		}
		if candidate.Type == target.Type {
			score++
		}
		if score == 0 {
			continue
		}
		scored = append(scored, Suggestion{
			MaterialID: candidate.ID,
			Title:      candidate.Title,
			Score:      score,
			Reason:     reason(target, candidate),
		})
	}

	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].Score != scored[j].Score {
			return scored[i].Score > scored[j].Score
		}
		return scored[i].MaterialID < scored[j].MaterialID
	})
	if limit > 0 && len(scored) > limit {
		scored = scored[:limit]
	}
	return scored
}

func reason(target, candidate domain.Material) string {
	shared := []string{}
	targetTags := map[string]bool{}
	for _, tag := range target.Tags {
		targetTags[tag] = true
	}
	for _, tag := range candidate.Tags {
		if targetTags[tag] {
			shared = append(shared, tag)
		}
	}
	if len(shared) > 0 {
		return "标签匹配: " + join(shared)
	}
	return "同类型资料"
}

func join(items []string) string {
	out := ""
	for i, item := range items {
		if i > 0 {
			out += ", "
		}
		out += item
	}
	return out
}

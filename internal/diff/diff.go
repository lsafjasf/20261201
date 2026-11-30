// Package diff aligns two Markdown documents into paragraph-level change rows.
package diff

import (
	"sort"
	"strings"

	"docdiff/internal/markdown"
)

const (
	// Added exists only in the new document.
	Added = "added"
	// Removed exists only in the old document.
	Removed = "removed"
	// Modified blocks pair up but differ beyond whitespace.
	Modified = "modified"
	// Unchanged blocks pair up with identical normalized text.
	Unchanged = "unchanged"

	// similarityThreshold is the minimum bigram Jaccard score for two
	// unmatched blocks to be treated as a semantic modification.
	similarityThreshold = 0.45
)

// Row is one aligned pair (or single side) of the comparison.
type Row struct {
	ID         int             `json:"id"`
	Type       string          `json:"type"`
	Old        *markdown.Block `json:"old,omitempty"`
	New        *markdown.Block `json:"new,omitempty"`
	Similarity float64         `json:"similarity,omitempty"`
}

// Compare splits both documents and aligns their blocks.
func Compare(oldSource, newSource string) []Row {
	oldBlocks := markdown.Split(oldSource)
	newBlocks := markdown.Split(newSource)

	matches := lcsMatches(oldBlocks, newBlocks)
	rows := make([]Row, 0, len(oldBlocks)+len(newBlocks))
	rowID := 0

	oldIdx, newIdx := 0, 0
	for _, match := range matches {
		rows = append(rows, pairStretch(oldBlocks[oldIdx:match.old], newBlocks[newIdx:match.cur], &rowID)...)
		rows = append(rows, Row{
			ID:   rowID,
			Type: Unchanged,
			Old:  &oldBlocks[match.old],
			New:  &newBlocks[match.cur],
		})
		rowID++
		oldIdx = match.old + 1
		newIdx = match.cur + 1
	}
	rows = append(rows, pairStretch(oldBlocks[oldIdx:], newBlocks[newIdx:], &rowID)...)
	return rows
}

type pair struct{ old, cur int }

func lcsMatches(oldBlocks, newBlocks []markdown.Block) []pair {
	oldNorm := make([]string, len(oldBlocks))
	for i, block := range oldBlocks {
		oldNorm[i] = normalize(block.Text)
	}
	newNorm := make([]string, len(newBlocks))
	for i, block := range newBlocks {
		newNorm[i] = normalize(block.Text)
	}

	rows, cols := len(oldNorm), len(newNorm)
	table := make([][]int, rows+1)
	for i := range table {
		table[i] = make([]int, cols+1)
	}
	for i := rows - 1; i >= 0; i-- {
		for j := cols - 1; j >= 0; j-- {
			if oldNorm[i] == newNorm[j] && oldNorm[i] != "" {
				table[i][j] = table[i+1][j+1] + 1
			} else if table[i+1][j] >= table[i][j+1] {
				table[i][j] = table[i+1][j]
			} else {
				table[i][j] = table[i][j+1]
			}
		}
	}

	matches := make([]pair, 0)
	i, j := 0, 0
	for i < rows && j < cols {
		if oldNorm[i] == newNorm[j] && oldNorm[i] != "" {
			matches = append(matches, pair{i, j})
			i++
			j++
		} else if table[i+1][j] >= table[i][j+1] {
			i++
		} else {
			j++
		}
	}
	return matches
}

// pairStretch greedily matches leftover blocks by content similarity.
func pairStretch(oldBlocks, newBlocks []markdown.Block, rowID *int) []Row {
	usedOld := make([]bool, len(oldBlocks))
	usedNew := make([]bool, len(newBlocks))
	type candidate struct {
		oldIdx, newIdx int
		score          float64
	}

	candidates := make([]candidate, 0)
	for i := range oldBlocks {
		for j := range newBlocks {
			score := Similarity(oldBlocks[i].Text, newBlocks[j].Text)
			if score >= similarityThreshold {
				candidates = append(candidates, candidate{i, j, score})
			}
		}
	}
	sort.SliceStable(candidates, func(a, b int) bool {
		return candidates[a].score > candidates[b].score
	})

	modified := make(map[int]candidate)
	for _, cand := range candidates {
		if usedOld[cand.oldIdx] || usedNew[cand.newIdx] {
			continue
		}
		usedOld[cand.oldIdx] = true
		usedNew[cand.newIdx] = true
		modified[cand.oldIdx] = cand
	}

	rows := make([]Row, 0, len(oldBlocks)+len(newBlocks))
	oldOnly, newOnly := make([]markdown.Block, 0), make([]markdown.Block, 0)
	for i := range oldBlocks {
		if cand, ok := modified[i]; ok {
			rows = append(rows, Row{
				ID:         *rowID,
				Type:       Modified,
				Old:        &oldBlocks[cand.oldIdx],
				New:        &newBlocks[cand.newIdx],
				Similarity: cand.score,
			})
			*rowID++
			continue
		}
		oldOnly = append(oldOnly, oldBlocks[i])
	}
	for j, block := range newBlocks {
		if !usedNew[j] {
			newOnly = append(newOnly, block)
		}
	}
	for _, block := range oldOnly {
		rows = append(rows, Row{ID: *rowID, Type: Removed, Old: &block})
		*rowID++
	}
	for _, block := range newOnly {
		rows = append(rows, Row{ID: *rowID, Type: Added, New: &block})
		*rowID++
	}
	return rows
}

// Similarity returns the rune-bigram Jaccard similarity of two strings.
func Similarity(a, b string) float64 {
	left := bigrams(normalize(a))
	right := bigrams(normalize(b))
	if len(left) == 0 || len(right) == 0 {
		return 0
	}
	intersection := 0
	for gram := range left {
		if right[gram] {
			intersection++
		}
	}
	union := len(left) + len(right) - intersection
	if union == 0 {
		return 0
	}
	return float64(intersection) / float64(union)
}

func bigrams(s string) map[string]bool {
	runes := []rune(s)
	if len(runes) < 2 {
		if len(runes) == 1 {
			return map[string]bool{string(runes): true}
		}
		return map[string]bool{}
	}
	grams := make(map[string]bool, len(runes)-1)
	for i := 0; i < len(runes)-1; i++ {
		grams[string(runes[i:i+2])] = true
	}
	return grams
}

func normalize(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

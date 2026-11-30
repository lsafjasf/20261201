package diff

import (
	"strings"

	"policy-diff/internal/store"
)

// Align 按顺序对齐两份文档的条款，生成对照序列与变化分组。
func Align(oldDoc, newDoc *store.Document) ([]store.DiffPair, []store.Group, store.Stats) {
	oldC := oldDoc.Clauses
	newC := newDoc.Clauses

	// 新文本中按文本索引条款，用于判定旧条款是否整体移动（条号变化）。
	newTextByText := make(map[string]store.Clause, len(newC))
	for _, clause := range newC {
		if _, ok := newTextByText[clause.Text]; !ok {
			newTextByText[clause.Text] = clause
		}
	}

	match := lcsAlign(oldC, newC)

	var pairs []store.DiffPair
	stats := store.Stats{}
	oi, ni := 0, 0

	for _, matchPair := range match {
		om, nm := matchPair[0], matchPair[1]

		for ; oi < om; oi++ {
			pairs = append(pairs, buildDeleted(oldC[oi], newTextByText, &stats))
		}
		for ; ni < nm; ni++ {
			pairs = append(pairs, store.DiffPair{
				Type:     store.ChangeAdded,
				GroupID:  -1,
				OldIndex: -1,
				NewIndex: ni,
				New:      &newC[ni],
			})
			stats.Added++
		}

		pair := store.DiffPair{
			Type:     store.ChangeSame,
			GroupID:  -1,
			OldIndex: om,
			NewIndex: nm,
			Old:      &oldC[om],
			New:      &newC[nm],
		}
		if oldC[om].Text != newC[nm].Text {
			pair.Type = store.ChangeModified
			pair.OldSegs, pair.NewSegs = CharSegments(oldC[om].Text, newC[nm].Text)
			stats.Modified++
		} else if oldC[om].Number != newC[nm].Number {
			pair.Type = store.ChangeMoved
			stats.Moved++
		} else {
			stats.Same++
		}
		pairs = append(pairs, pair)
		oi, ni = om+1, nm+1
	}

	for ; oi < len(oldC); oi++ {
		pairs = append(pairs, buildDeleted(oldC[oi], newTextByText, &stats))
	}
	for ; ni < len(newC); ni++ {
		pairs = append(pairs, store.DiffPair{
			Type:     store.ChangeAdded,
			GroupID:  -1,
			OldIndex: -1,
			NewIndex: ni,
			New:      &newC[ni],
		})
		stats.Added++
	}

	groups := groupPairs(pairs)
	return pairs, groups, stats
}

func buildDeleted(clause store.Clause, newTextByText map[string]store.Clause, stats *store.Stats) store.DiffPair {
	pair := store.DiffPair{
		Type:     store.ChangeDeleted,
		GroupID:  -1,
		OldIndex: clause.Index,
		NewIndex: -1,
		Old:      &clause,
	}
	// 文本在新文件中仍存在但条号变化，标记为移动而非删除。
	if newClause, ok := newTextByText[clause.Text]; ok && newClause.Number != clause.Number {
		pair.Type = store.ChangeMoved
		stats.Moved++
		return pair
	}
	stats.Deleted++
	return pair
}

// lcsAlign 用动态规划求条款级 LCS，返回匹配上的 (旧下标, 新下标) 序列。
func lcsAlign(oldC, newC []store.Clause) [][2]int {
	rows, cols := len(oldC)+1, len(newC)+1
	score := make([][]int, rows)
	dir := make([][]byte, rows)
	for i := range score {
		score[i] = make([]int, cols)
		dir[i] = make([]byte, cols)
	}

	for i := 1; i < rows; i++ {
		for j := 1; j < cols; j++ {
			if s := pairScore(oldC[i-1], newC[j-1]); s > 0 {
				score[i][j] = score[i-1][j-1] + s
				dir[i][j] = 1
			}
			if score[i-1][j] > score[i][j] {
				score[i][j] = score[i-1][j]
				dir[i][j] = 2
			}
			if score[i][j-1] > score[i][j] {
				score[i][j] = score[i][j-1]
				dir[i][j] = 3
			}
		}
	}

	var matches [][2]int
	i, j := len(oldC), len(newC)
	for i > 0 && j > 0 {
		switch dir[i][j] {
		case 1:
			matches = append(matches, [2]int{i - 1, j - 1})
			i--
			j--
		case 2:
			i--
		default:
			j--
		}
	}
	for l, r := 0, len(matches)-1; l < r; l, r = l+1, r-1 {
		matches[l], matches[r] = matches[r], matches[l]
	}
	return matches
}

// pairScore 给出两条条款的匹配分：同条号高权重，文本相似作兜底。
func pairScore(a, b store.Clause) int {
	if a.Text == b.Text {
		if a.Number == b.Number {
			return 100
		}
		return 95 // 同文本不同条号：条款移动，优先级高于同条号异文（80）
	}
	if a.Number != "" && a.Number == b.Number {
		return 80
	}
	sim := textSimilarity(a.Text, b.Text)
	if sim >= 0.55 {
		return int(sim * 40)
	}
	return 0
}

// textSimilarity 基于字符二元组 Jaccard 相似度。
func textSimilarity(a, b string) float64 {
	if a == "" || b == "" {
		return 0
	}
	sa := bigrams(a)
	sb := bigrams(b)
	if len(sa) == 0 || len(sb) == 0 {
		return 0
	}
	inter := 0
	for gram := range sa {
		if sb[gram] {
			inter++
		}
	}
	return float64(inter) / float64(len(sa)+len(sb)-inter)
}

func bigrams(s string) map[string]bool {
	runes := []rune(strings.ReplaceAll(s, " ", ""))
	set := make(map[string]bool, len(runes))
	for i := 0; i+1 < len(runes); i++ {
		set[string(runes[i:i+2])] = true
	}
	return set
}

// groupPairs 把连续的变化条款（新增/删除/表述变化）分成说明组。
func groupPairs(pairs []store.DiffPair) []store.Group {
	var groups []store.Group
	var cur []int

	flush := func() {
		if len(cur) == 0 {
			return
		}
		id := len(groups)
		indices := append([]int(nil), cur...)
		for _, idx := range indices {
			pairs[idx].GroupID = id
		}
		groups = append(groups, store.Group{
			ID:        id,
			Type:      pairs[indices[0]].Type,
			PairIndex: indices,
		})
		cur = nil
	}

	for i, pair := range pairs {
		switch pair.Type {
		case store.ChangeAdded, store.ChangeDeleted, store.ChangeModified:
			if len(cur) > 0 && pairs[cur[len(cur)-1]].Type != pair.Type {
				flush()
			}
			cur = append(cur, i)
		default:
			flush()
		}
	}
	flush()
	return groups
}

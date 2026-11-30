package summary

import "summaryapp/internal/model"

// splitUnits 按 rune 切分文本，中文与英文都能得到稳定的最小差异单元。
func splitUnits(text string) []string {
	runes := []rune(text)
	units := make([]string, 0, len(runes))
	for _, r := range runes {
		units = append(units, string(r))
	}
	return units
}

// Diff 基于 LCS 计算 old -> new 的字符级差异，并合并相邻同类操作。
func Diff(oldText, newText string) model.DiffResult {
	a := splitUnits(oldText)
	b := splitUnits(newText)

	// lcs[i][j] = a[i:] 与 b[j:] 的最长公共子序列长度。
	n, m := len(a), len(b)
	lcs := make([][]int, n+1)
	for i := range lcs {
		lcs[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else if lcs[i+1][j] >= lcs[i][j+1] {
				lcs[i][j] = lcs[i+1][j]
			} else {
				lcs[i][j] = lcs[i][j+1]
			}
		}
	}

	type rawSeg struct {
		op   model.DiffOp
		text string
	}
	var raw []rawSeg
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case a[i] == b[j]:
			raw = append(raw, rawSeg{model.OpEqual, a[i]})
			i++
			j++
		case lcs[i+1][j] >= lcs[i][j+1]:
			raw = append(raw, rawSeg{model.OpDelete, a[i]})
			i++
		default:
			raw = append(raw, rawSeg{model.OpInsert, b[j]})
			j++
		}
	}
	for i < n {
		raw = append(raw, rawSeg{model.OpDelete, a[i]})
		i++
	}
	for j < m {
		raw = append(raw, rawSeg{model.OpInsert, b[j]})
		j++
	}

	result := model.DiffResult{Segments: []model.DiffSegment{}}
	for _, seg := range raw {
		last := len(result.Segments) - 1
		if last >= 0 && result.Segments[last].Op == seg.op {
			result.Segments[last].Text += seg.text
		} else {
			result.Segments = append(result.Segments, model.DiffSegment{Op: seg.op, Text: seg.text})
		}
		switch seg.op {
		case model.OpInsert:
			result.Added += len([]rune(seg.text))
		case model.OpDelete:
			result.Removed += len([]rune(seg.text))
		}
	}
	result.Changed = result.Added > 0 || result.Removed > 0
	return result
}

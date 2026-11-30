package model

import (
	"sort"
	"strings"
	"time"

	"notemerger/internal/domain"
)

// clusterWithinTheme 对同一主题下的观点做贪心聚合：
// 共享非主题种子关键词（且至少两篇观点出现）即合并；
// 否则用 Jaccard 相似度兜底，仍不相似则独立成段。
func clusterWithinTheme(themeKey string, recs []pointRec, df map[string]int) [][]pointRec {
	seedTokens := seedAliases(themeKey)
	var clusters [][]pointRec

	for _, rec := range recs {
		placed := false
		for i := range clusters {
			if shouldMerge(rec, clusters[i], seedTokens, df) {
				clusters[i] = append(clusters[i], rec)
				placed = true
				break
			}
		}
		if !placed {
			clusters = append(clusters, []pointRec{rec})
		}
	}

	sort.SliceStable(clusters, func(i, j int) bool {
		return len(clusters[i]) > len(clusters[j])
	})
	return clusters
}

func shouldMerge(rec pointRec, cluster []pointRec, seedTokens map[string]bool, df map[string]int) bool {
	rep := cluster[0]
	for token := range rec.tokens {
		if seedTokens[token] || df[token] < 2 {
			continue
		}
		if rep.tokens[token] {
			return true
		}
	}
	return jaccard(rec.tokens, rep.tokens) >= 0.34
}

func jaccard(a, b map[string]bool) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	inter := 0
	for token := range a {
		if b[token] {
			inter++
		}
	}
	union := len(a) + len(b) - inter
	return float64(inter) / float64(union)
}

// buildParagraph 生成段落文字并完整保留每个观点的出处。
func buildParagraph(cluster []pointRec, now time.Time) domain.Paragraph {
	sources := make([]domain.SourcePoint, 0, len(cluster))
	seen := map[string]bool{}
	var parts []string

	for _, rec := range cluster {
		sources = append(sources, rec.source)
		if !seen[rec.source.Content] {
			seen[rec.source.Content] = true
			parts = append(parts, rec.source.Content)
		}
	}

	text := strings.Join(parts, "；")
	if len(parts) > 1 {
		text = "综合 " + itoa(len(parts)) + " 条观点：" + text
	}

	return domain.Paragraph{
		ID:        paragraphID(sources),
		Text:      text,
		Sources:   sources,
		Accepted:  false,
		Deleted:   false,
		CreatedAt: now,
		UpdatedAt: now,
	}
}

// paragraphID 由来源观点确定性生成，方便测试与追溯。
func paragraphID(sources []domain.SourcePoint) string {
	keys := make([]string, 0, len(sources))
	for _, src := range sources {
		keys = append(keys, src.NoteID+"/"+src.PointID)
	}
	sort.Strings(keys)
	return "para_" + stableHash(strings.Join(keys, "|"))
}

func stableHash(s string) string {
	// FNV-1a，标准库 hash/fnv 亦可，这里手写保持实现透明。
	var h uint32 = 2166136261
	for _, b := range []byte(s) {
		h ^= uint32(b)
		h *= 16777619
	}
	const hex = "0123456789abcdef"
	out := make([]byte, 8)
	for i := 7; i >= 0; i-- {
		out[i] = hex[h&0xf]
		h >>= 4
	}
	return string(out)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

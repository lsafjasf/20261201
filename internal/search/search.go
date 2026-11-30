// Package search ranks indexed paragraphs against a natural-language query.
package search

import (
	"html"
	"sort"
	"strings"

	"docsearch/internal/store"
	"docsearch/internal/tokenize"
)

// Result is one ranked paragraph plus file metadata.
type Result struct {
	store.Hit
	AbsPath string `json:"abs_path"`
}

// Engine is stateless: it scores against a loaded index snapshot.
type Engine struct{}

func New() *Engine { return &Engine{} }

// Score ranks paragraphs. queryTokens come from local tokenization and
// modelTokens from the (mock) model; both contribute, unioned by weight.
func (e *Engine) Score(idx store.IndexDoc, query string, modelTokens []string, limit int) []Result {
	weights := tokenize.Weighted(query)
	for _, t := range modelTokens {
		t = strings.TrimSpace(strings.ToLower(t))
		if t == "" {
			continue
		}
		if _, ok := weights[t]; !ok {
			weights[t] = 2
		}
	}
	if len(weights) == 0 || limit <= 0 {
		return nil
	}

	modByPath := make(map[string]store.FileMeta, len(idx.Files))
	for _, f := range idx.Files {
		modByPath[f.RelPath] = f
	}

	queryLower := strings.ToLower(query)
	var results []Result
	for _, p := range idx.Paragraphs {
		textLower := strings.ToLower(p.Text)
		paraWeights := tokenize.Weighted(p.Text)
		score := 0.0
		hits := 0
		for tok, w := range weights {
			if _, ok := paraWeights[tok]; ok {
				score += w
				hits++
			}
		}
		if hits == 0 {
			continue
		}
		if strings.Contains(textLower, queryLower) && len([]rune(queryLower)) >= 2 {
			score += 4 // contiguous natural-language phrase bonus
		}
		// Normalize so long paragraphs don't dominate, plus coverage bias.
		length := float64(len([]rune(p.Text)))
		score = score*float64(hits)/length*50 + float64(hits)*1.5

		meta := modByPath[p.RelPath]
		results = append(results, Result{
			Hit: store.Hit{
				RelPath:   p.RelPath,
				ModTime:   meta.ModTime.Format("2006-01-02 15:04:05"),
				StartLine: p.StartLine,
				EndLine:   p.EndLine,
				Score:     round2(score),
				Snippet:   Snippet(p.Text, weights),
			},
			AbsPath: meta.AbsPath,
		})
	}

	sort.SliceStable(results, func(i, j int) bool {
		if results[i].Score != results[j].Score {
			return results[i].Score > results[j].Score
		}
		if results[i].RelPath != results[j].RelPath {
			return results[i].RelPath < results[j].RelPath
		}
		return results[i].StartLine < results[j].StartLine
	})
	if len(results) > limit {
		results = results[:limit]
	}
	return results
}

// Snippet returns an HTML-escaped paragraph excerpt with matched tokens
// wrapped in <mark>. The longest tokens are matched first.
func Snippet(text string, weights map[string]float64) string {
	const maxRunes = 220
	runes := []rune(text)
	excerpt := text
	if len(runes) > maxRunes {
		excerpt = strings.TrimSpace(string(runes[:maxRunes])) + "…"
	}

	toks := make([]string, 0, len(weights))
	for t := range weights {
		toks = append(toks, t)
	}
	sort.Slice(toks, func(i, j int) bool { return len(toks[i]) > len(toks[j]) })

	escaped := html.EscapeString(excerpt)
	lower := strings.ToLower(escaped)
	type span struct{ start, end int }
	var spans []span
	for _, t := range toks {
		needle := strings.ToLower(html.EscapeString(t))
		if needle == "" {
			continue
		}
		from := 0
		for {
			idx := strings.Index(lower[from:], needle)
			if idx < 0 {
				break
			}
			start := from + idx
			from = start + len(needle)
			spans = append(spans, span{start, from})
		}
	}
	if len(spans) == 0 {
		return escaped
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].start < spans[j].start })

	var b strings.Builder
	cursor := 0
	lastEnd := -1
	for _, sp := range spans {
		if sp.start < lastEnd {
			continue // nested match inside an already highlighted span
		}
		b.WriteString(escaped[cursor:sp.start])
		b.WriteString("<mark>")
		b.WriteString(escaped[sp.start:sp.end])
		b.WriteString("</mark>")
		cursor = sp.end
		lastEnd = sp.end
	}
	b.WriteString(escaped[cursor:])
	return b.String()
}

func round2(v float64) float64 {
	return float64(int(v*100+0.5)) / 100
}

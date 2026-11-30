// Package model is a fully local, deterministic stand-in for an LLM. It
// performs keyword retrieval over ingested paragraphs and synthesizes an
// answer whose every factual sentence carries a citation. Replace this
// package with a real model client without touching the HTTP layer.
package model

import (
	"fmt"
	"sort"
	"strings"

	"kbqa/internal/store"
)

// Match is one retrieved paragraph with its relevance score.
type Match struct {
	Doc      *store.Document
	Para     store.Paragraph
	Score    int
	HitCount int
}

// Answer is the mock model output for one question.
type Answer struct {
	Text         string
	Citations    []store.Citation
	Insufficient bool
}

// Engine answers questions from the documents currently in the store.
type Engine struct {
	topK int
}

// NewEngine builds the mock model with default retrieval thresholds.
func NewEngine() *Engine {
	return &Engine{topK: 4}
}

// Rewrite folds the last user question into a vague follow-up so continuous
// questions such as "然后呢？" keep the original search topic.
func (e *Engine) Rewrite(question string, history []store.Message) string {
	question = strings.TrimSpace(question)
	tokens := uniqueTokens(tokenize(question))
	if !isVague(question, tokens) || len(history) == 0 {
		return question
	}
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role == "user" {
			prev := strings.TrimSpace(history[i].Text)
			if prev != "" {
				return prev + " " + question
			}
		}
	}
	return question
}

// Search ranks paragraphs across all documents for the rewritten question.
func (e *Engine) Search(docs []*store.Document, rewritten string) []Match {
	queryTokens := uniqueTokens(tokenize(rewritten))
	if len(queryTokens) == 0 {
		return nil
	}

	var matches []Match
	for _, doc := range docs {
		for _, para := range doc.Paragraphs {
			haystack := strings.ToLower(para.Heading + "\n" + para.Text)
			score, hits := 0, 0
			for _, token := range queryTokens {
				switch {
				case strings.Contains(haystack, token):
					hits++
					weight := 1
					if strings.Contains(strings.ToLower(para.Heading), token) {
						weight = 3
					}
					score += weight * strings.Count(haystack, token)
				}
			}
			if hits > 0 {
				matches = append(matches, Match{Doc: doc, Para: para, Score: score, HitCount: hits})
			}
		}
	}
	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].Score != matches[j].Score {
			return matches[i].Score > matches[j].Score
		}
		if matches[i].HitCount != matches[j].HitCount {
			return matches[i].HitCount > matches[j].HitCount
		}
		return matches[i].Doc.Filename < matches[j].Doc.Filename
	})

	filtered := matches[:0]
	for _, m := range matches {
		coverage := float64(m.HitCount) / float64(len(queryTokens))
		if m.HitCount >= 2 || coverage >= 1.0/3.0 || hasContentRune(m, queryTokens) {
			filtered = append(filtered, m)
		}
	}
	if len(filtered) > e.topK {
		filtered = filtered[:e.topK]
	}
	return filtered
}

// hasContentRune reports whether a hit contains a rune that carries topic
// meaning, filtering generic matches built only from stop characters.
func hasContentRune(m Match, queryTokens []string) bool {
	for _, token := range queryTokens {
		if !strings.Contains(strings.ToLower(m.Para.Heading+"\n"+m.Para.Text), token) {
			continue
		}
		for _, r := range token {
			if !cjkStop[r] {
				return true
			}
		}
	}
	return false
}

// Answer produces a citation-backed answer or an "insufficient information"
// notice when no paragraph supports the question.
func (e *Engine) Answer(question string, history []store.Message, docs []*store.Document) Answer {
	rewritten := e.Rewrite(question, history)
	matches := e.Search(docs, rewritten)
	if len(matches) == 0 {
		return Answer{
			Text: "知识库中的现有资料不足以回答这个问题。" +
				"请补充相关文档，或换一个更具体的关键词后再问。",
			Insufficient: true,
		}
	}

	var b strings.Builder
	b.WriteString("根据知识库中的资料：\n")
	citations := make([]store.Citation, 0, len(matches))
	for i, m := range matches {
		citation := store.Citation{
			DocumentID:  m.Doc.ID,
			Filename:    m.Doc.Filename,
			Version:     m.Doc.Version,
			ParagraphID: m.Para.ID,
			Index:       m.Para.Index,
			Heading:     m.Para.Heading,
			Snippet:     snippet(m.Para.Text),
			CharStart:   m.Para.CharStart,
			CharEnd:     m.Para.CharEnd,
		}
		citations = append(citations, citation)

		location := m.Doc.Filename
		if m.Para.Heading != "" {
			location += " / " + m.Para.Heading
		}
		b.WriteString(fmt.Sprintf("\n%d. %s（出处：%s）[%d]",
			i+1, strings.TrimSpace(m.Para.Text), location, i+1))
	}
	b.WriteString("\n\n点击每条引用可在右侧文档预览中定位到对应段落。")
	return Answer{Text: b.String(), Citations: citations}
}

func snippet(text string) string {
	text = strings.TrimSpace(text)
	const maxRunes = 120
	runes := []rune(text)
	if len(runes) <= maxRunes {
		return text
	}
	return strings.TrimSpace(string(runes[:maxRunes])) + "…"
}

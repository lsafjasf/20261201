package main

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

type appError struct {
	Status  int
	Message string
}

func (e *appError) Error() string {
	return e.Message
}

func (a *App) bootstrap() BootstrapResponse {
	a.mu.Lock()
	defer a.mu.Unlock()
	return BootstrapResponse{
		Document: cloneDocument(a.store.Documents[0]),
		Tones:    append([]Tone(nil), toneCatalog...),
	}
}

func (a *App) analyze(docID, tone string) (*AnalyzeResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	doc, ok := a.document(docID)
	if !ok {
		return nil, &appError{Status: 404, Message: "文稿不存在"}
	}
	version, ok := documentVersion(doc, doc.CurrentVersionID)
	if !ok {
		return nil, &appError{Status: 500, Message: "当前版本状态异常"}
	}
	response := analyzeDocument(doc, version, tone)
	return &response, nil
}

func (a *App) apply(docID string, request ApplyRequest) (*Document, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	doc, ok := a.document(docID)
	if !ok {
		return nil, &appError{Status: 404, Message: "文稿不存在"}
	}
	current, ok := documentVersion(doc, doc.CurrentVersionID)
	if !ok {
		return nil, &appError{Status: 500, Message: "当前版本状态异常"}
	}
	if request.BaseVersionID != current.ID {
		return nil, &appError{Status: 409, Message: "文本已发生变化，请重新生成建议"}
	}
	if len(request.SuggestionIDs) == 0 {
		return nil, &appError{Status: 400, Message: "请至少选择一条建议"}
	}

	analysis := analyzeDocument(doc, current, request.Tone)
	byID := make(map[string]Suggestion, len(analysis.Items))
	for _, item := range analysis.Items {
		byID[item.ID] = item
	}

	selected := make([]Suggestion, 0, len(request.SuggestionIDs))
	seen := map[string]bool{}
	for _, id := range request.SuggestionIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		item, exists := byID[id]
		if !exists {
			return nil, &appError{Status: 400, Message: "建议已失效，请重新生成"}
		}
		if !item.Changed {
			return nil, &appError{Status: 400, Message: "该句没有可安全应用的改写"}
		}
		selected = append(selected, item)
	}
	if len(selected) == 0 {
		return nil, &appError{Status: 400, Message: "请至少选择一条有效建议"}
	}

	positions := make(map[string]int, len(current.Sentences))
	for index, sentence := range current.Sentences {
		positions[sentence.ID] = index
	}
	occupied := make([]bool, len(current.Sentences))
	starts := make(map[int]Suggestion)
	for _, item := range selected {
		start, exists := positions[item.SentenceIDs[0]]
		if !exists || start+len(item.SentenceIDs) > len(current.Sentences) {
			return nil, &appError{Status: 400, Message: "建议影响范围已失效"}
		}
		for index := start; index < start+len(item.SentenceIDs); index++ {
			if occupied[index] {
				return nil, &appError{Status: 400, Message: "单句与跨句建议存在重叠，请取消其中一项"}
			}
			occupied[index] = true
		}
		starts[start] = item
	}

	result := make([]Sentence, 0, len(current.Sentences))
	for index := 0; index < len(current.Sentences); {
		item, exists := starts[index]
		if !exists {
			result = append(result, Sentence{
				ID:         fmt.Sprintf("S%d", len(result)+1),
				Text:       current.Sentences[index].Text,
				SourceRefs: append([]string(nil), current.Sentences[index].SourceRefs...),
			})
			index++
			continue
		}

		base := current.Sentences[index : index+len(item.SentenceIDs)]
		unionRefs := mergeSourceRefs(base)
		for proposedIndex, text := range item.ProposedSentences {
			refs := unionRefs
			if item.Kind == "cross" && len(item.ProposedSentences) == len(base) {
				refs = append([]string(nil), base[proposedIndex].SourceRefs...)
			}
			result = append(result, Sentence{
				ID:         fmt.Sprintf("S%d", len(result)+1),
				Text:       strings.TrimSpace(text),
				SourceRefs: append([]string(nil), refs...),
			})
		}
		index += len(item.SentenceIDs)
	}

	newText := joinSentences(result)
	if len(missingGuards(sentenceText(current.Sentences), newText, doc.Glossary)) > 0 {
		return nil, &appError{Status: 409, Message: "保护项校验未通过，未写入新版本"}
	}

	version, err := a.appendVersion(doc, current, result, "rewrite", applyLabel(selected, request.Tone), VersionChange{
		Tone:    request.Tone,
		Applied: len(selected),
		Summary: fmt.Sprintf("采纳 %d 处建议", len(selected)),
	})
	if err != nil {
		return nil, err
	}
	doc.CurrentVersionID = version.ID
	if err := a.persistLocked(); err != nil {
		return nil, &appError{Status: 500, Message: err.Error()}
	}
	return cloneDocument(doc), nil
}

func (a *App) checkout(docID string, request CheckoutRequest) (*Document, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	doc, ok := a.document(docID)
	if !ok {
		return nil, &appError{Status: 404, Message: "文稿不存在"}
	}
	if request.VersionID == doc.CurrentVersionID {
		return nil, &appError{Status: 400, Message: "当前已在该版本"}
	}
	if _, exists := documentVersion(doc, request.VersionID); !exists {
		return nil, &appError{Status: 404, Message: "目标版本不存在"}
	}
	doc.CurrentVersionID = request.VersionID
	if err := a.persistLocked(); err != nil {
		return nil, &appError{Status: 500, Message: err.Error()}
	}
	return cloneDocument(doc), nil
}

func (a *App) updateSource(docID string, request SourceRequest) (*Document, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	doc, ok := a.document(docID)
	if !ok {
		return nil, &appError{Status: 404, Message: "文稿不存在"}
	}
	text := strings.TrimSpace(request.Text)
	if text == "" {
		return nil, &appError{Status: 400, Message: "原文不能为空"}
	}
	if utf8.RuneCountInString(text) > 20000 {
		return nil, &appError{Status: 400, Message: "原文不能超过 20000 字"}
	}
	sentences := buildSentences(text)
	if len(sentences) == 0 {
		return nil, &appError{Status: 400, Message: "没有识别到有效句子"}
	}
	current, exists := documentVersion(doc, doc.CurrentVersionID)
	if !exists {
		return nil, &appError{Status: 500, Message: "当前版本状态异常"}
	}
	title := strings.TrimSpace(request.Title)
	if title != "" {
		doc.Title = title
	}
	version, err := a.appendVersion(doc, current, sentences, "source", "手动更新原文", VersionChange{
		Summary:    "重新载入原文",
		SourceKind: "source",
	})
	if err != nil {
		return nil, err
	}
	doc.CurrentVersionID = version.ID
	if err := a.persistLocked(); err != nil {
		return nil, &appError{Status: 500, Message: err.Error()}
	}
	return cloneDocument(doc), nil
}

func (a *App) appendVersion(doc *Document, parent *Version, sentences []Sentence, kind, label string, change VersionChange) (*Version, error) {
	number := 0
	for _, version := range doc.Versions {
		if version.Number > number {
			number = version.Number
		}
	}
	number++
	version := &Version{
		ID:        fmt.Sprintf("v%d", number),
		Number:    number,
		ParentID:  parent.ID,
		Kind:      kind,
		Label:     label,
		Text:      joinSentences(sentences),
		Sentences: cloneSentences(sentences),
		CreatedAt: nowStamp(),
		Change:    change,
	}
	doc.Versions = append(doc.Versions, version)
	return version, nil
}

func applyLabel(selected []Suggestion, tone string) string {
	toneName := tone
	for _, item := range toneCatalog {
		if item.ID == tone {
			toneName = item.Name
			break
		}
	}
	if len(selected) == 1 && selected[0].Kind == "cross" {
		return toneName + " · 跨句改写"
	}
	return fmt.Sprintf("%s · 采纳 %d 处", toneName, len(selected))
}

func mergeSourceRefs(sentences []Sentence) []string {
	seen := map[string]bool{}
	refs := make([]string, 0)
	for _, sentence := range sentences {
		for _, ref := range sentence.SourceRefs {
			if !seen[ref] {
				seen[ref] = true
				refs = append(refs, ref)
			}
		}
	}
	sort.SliceStable(refs, func(i, j int) bool {
		return refs[i] < refs[j]
	})
	return refs
}

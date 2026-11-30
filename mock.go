package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	spacePattern   = regexp.MustCompile(`[ \t\x{3000}]+`)
	headingPattern = regexp.MustCompile(`^#{1,3}\s+`)
)

var sectionFallbacks = []string{"问题浮现", "深层原因", "重建路径", "延伸思考"}
var layerTitles = []string{"机制拆解", "具体例证", "行动线索"}

func newID(prefix string) string {
	buffer := make([]byte, 5)
	if _, err := rand.Read(buffer); err != nil {
		return fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano())
	}
	return prefix + "_" + hex.EncodeToString(buffer)
}

func generateMockDraft(source, requestedTitle string) Draft {
	paragraphs := splitParagraphs(source)
	sentences := collectSentences(paragraphs)
	title := strings.TrimSpace(requestedTitle)
	if title == "" {
		title = inferTitle(paragraphs, sentences)
	}
	thesis := "文章围绕一个核心问题展开，并通过现象、原因与行动三个层次完成论证。"
	if len(sentences) > 0 {
		thesis = truncateRunes(cleanSentence(sentences[0]), 96)
	}

	sectionCount := 3
	if len(sentences) < 6 {
		sectionCount = 2
	}
	if len(paragraphs) >= 8 {
		sectionCount = 4
	}

	outline := make([]Node, 0, sectionCount)
	cursor := 0
	for sectionIndex := 0; sectionIndex < sectionCount; sectionIndex++ {
		headline := sectionFallbacks[sectionIndex%len(sectionFallbacks)]
		if sectionIndex < len(paragraphs) {
			headline += " · " + headlineFromText(paragraphs[sectionIndex], 18)
		}

		section := Node{
			ID:        newID("n"),
			Title:     headline,
			CorePoint: sentenceAt(sentences, cursor, thesis),
			Children:  make([]Node, 0, 2),
		}
		cursor++
		for childIndex := 0; childIndex < 2; childIndex++ {
			childSentence := sentenceAt(sentences, cursor, section.CorePoint)
			child := Node{
				ID:        newID("n"),
				Title:     headlineFromText(childSentence, 22),
				CorePoint: childSentence,
				Children:  make([]Node, 0, 1),
			}
			cursor++
			leafSentence := sentenceAt(sentences, cursor, childSentence)
			child.Children = append(child.Children, Node{
				ID:        newID("n"),
				Title:     layerTitles[(sectionIndex+childIndex)%len(layerTitles)],
				CorePoint: leafSentence,
			})
			cursor++
			section.Children = append(section.Children, child)
		}
		outline = append(outline, section)
	}

	return Draft{
		Title:     truncateRunes(title, 80),
		Thesis:    thesis,
		Outline:   outline,
		UpdatedAt: time.Now().UTC(),
	}
}

func splitParagraphs(source string) []string {
	source = strings.ReplaceAll(source, "\r\n", "\n")
	source = strings.ReplaceAll(source, "\r", "\n")
	parts := strings.Split(source, "\n")
	paragraphs := make([]string, 0, len(parts))
	for _, part := range parts {
		line := strings.TrimSpace(headingPattern.ReplaceAllString(part, ""))
		line = spacePattern.ReplaceAllString(line, " ")
		if line == "" {
			continue
		}
		paragraphs = append(paragraphs, line)
	}
	if len(paragraphs) == 0 {
		return []string{strings.TrimSpace(source)}
	}
	return paragraphs
}

func collectSentences(paragraphs []string) []string {
	separators := func(r rune) bool {
		return r == '。' || r == '！' || r == '？' || r == '!' || r == '?' || r == '；' || r == ';'
	}
	sentences := make([]string, 0, len(paragraphs)*2)
	for _, paragraph := range paragraphs {
		for _, sentence := range strings.FieldsFunc(paragraph, separators) {
			sentence = cleanSentence(sentence)
			if utf8.RuneCountInString(sentence) >= 6 {
				sentences = append(sentences, sentence)
			}
		}
	}
	if len(sentences) == 0 {
		for _, paragraph := range paragraphs {
			sentences = append(sentences, truncateRunes(cleanSentence(paragraph), 90))
		}
	}
	return sentences
}

func cleanSentence(value string) string {
	value = strings.TrimSpace(value)
	value = strings.TrimLeft(value, "，,、：: ")
	value = strings.TrimSpace(value)
	value = strings.Trim(value, "「」\"'“”")
	return strings.TrimSpace(value)
}

func inferTitle(paragraphs, sentences []string) string {
	if len(paragraphs) > 0 {
		candidate := headlineFromText(paragraphs[0], 24)
		if utf8.RuneCountInString(candidate) >= 6 {
			return candidate
		}
	}
	if len(sentences) > 0 {
		return headlineFromText(sentences[0], 24)
	}
	return "未命名长文"
}

func headlineFromText(value string, limit int) string {
	value = cleanSentence(value)
	for _, prefix := range []string{"更准确地说，", "换句话说，", "也就是说，", "事实上，", "与此同时，"} {
		value = strings.TrimPrefix(value, prefix)
	}
	value = strings.TrimPrefix(value, "是")
	if index := strings.IndexAny(value, "。！？!?；;，,：:"); index > 0 {
		value = value[:index]
	}
	value = strings.TrimSpace(value)
	if value == "" {
		value = "待延续的观点"
	}
	if utf8.RuneCountInString(value) > limit {
		value = truncateRunes(value, limit)
	}
	return value
}

func sentenceAt(sentences []string, index int, fallback string) string {
	if len(sentences) == 0 {
		return truncateRunes(fallback, 110)
	}
	return truncateRunes(sentences[index%len(sentences)], 110)
}

func truncateRunes(value string, limit int) string {
	if utf8.RuneCountInString(value) <= limit {
		return value
	}
	runes := []rune(value)
	return string(runes[:limit]) + "…"
}

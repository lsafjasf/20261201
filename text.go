package main

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

func splitSentences(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	runes := []rune(text)
	sentences := make([]string, 0)
	current := make([]rune, 0, 64)

	flush := func() {
		value := strings.TrimSpace(string(current))
		if value != "" {
			sentences = append(sentences, value)
		}
		current = current[:0]
	}

	for index := 0; index < len(runes); index++ {
		char := runes[index]
		if char == '\n' {
			flush()
			continue
		}
		current = append(current, char)
		if !strings.ContainsRune("。！？!?", char) {
			continue
		}
		for index+1 < len(runes) && strings.ContainsRune("”’」』》\"'", runes[index+1]) {
			index++
			current = append(current, runes[index])
		}
		flush()
	}
	flush()
	return sentences
}

func buildSentences(text string) []Sentence {
	parts := splitSentences(text)
	sentences := make([]Sentence, 0, len(parts))
	for index, part := range parts {
		sentences = append(sentences, Sentence{
			ID:         fmt.Sprintf("S%d", index+1),
			Text:       part,
			SourceRefs: []string{fmt.Sprintf("原句 %02d", index+1)},
		})
	}
	return sentences
}

func joinSentences(sentences []Sentence) string {
	var builder strings.Builder
	for index, sentence := range sentences {
		if index > 0 && needsSentenceSpace(sentences[index-1].Text, sentence.Text) {
			builder.WriteByte(' ')
		}
		builder.WriteString(sentence.Text)
	}
	return builder.String()
}

func needsSentenceSpace(previous, next string) bool {
	if previous == "" || next == "" {
		return false
	}
	last, _ := utf8.DecodeLastRuneInString(previous)
	first, _ := utf8.DecodeRuneInString(next)
	if last >= utf8.RuneSelf || first >= utf8.RuneSelf {
		return false
	}
	return strings.ContainsRune(".!?", last) && (isASCIIWord(first))
}

func isASCIIWord(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
}

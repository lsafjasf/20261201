// Package docparse splits uploaded Markdown or plain text into citable
// paragraphs with headings and byte offsets inside the raw document.
package docparse

import (
	"path/filepath"
	"regexp"
	"strings"

	"kbqa/internal/store"
)

var (
	headingRE = regexp.MustCompile(`^#{1,6}\s+(.+?)\s*#*\s*$`)
	blankRE   = regexp.MustCompile(`^\s*$`)
	// Markdown decorations removed from the searchable/plain text.
	mdImageRE = regexp.MustCompile(`!\[([^\]]*)\]\([^)]*\)`)
	mdLinkRE  = regexp.MustCompile(`\[([^\]]+)\]\([^)]*\)`)
	mdBoldRE  = regexp.MustCompile(`\*\*|__`)
	mdCodeRE  = regexp.MustCompile("`")
	mdQuoteRE = regexp.MustCompile(`(?m)^>\s?`)
	mdListRE  = regexp.MustCompile(`(?m)^\s*(?:[-*+]|\d+[.)])\s+`)
	mdHeadRE  = regexp.MustCompile(`(?m)^#{1,6}\s+`)
)

// IsSupported reports whether the filename can be ingested.
func IsSupported(filename string) bool {
	switch strings.ToLower(filepath.Ext(filename)) {
	case ".md", ".markdown", ".txt", ".text":
		return true
	default:
		return false
	}
}

// Parse breaks content into paragraphs. Paragraph IDs are left empty and
// assigned by the caller together with document identity and version.
func Parse(filename, content string) []store.Paragraph {
	markdown := isMarkdown(filename)
	lines := splitLines(content)

	var paragraphs []store.Paragraph
	var block []string
	blockStart := -1
	blockEnd := 0
	currentHeading := ""

	flush := func() {
		if len(block) == 0 {
			return
		}
		raw := strings.Join(block, "\n")
		text := raw
		heading := currentHeading
		if markdown {
			if h := headingRE.FindStringSubmatch(raw); h != nil {
				heading = strings.TrimSpace(h[1])
			}
			text = stripMarkdown(raw)
		}
		text = strings.TrimSpace(text)
		if text != "" {
			paragraphs = append(paragraphs, store.Paragraph{
				Index:     len(paragraphs),
				Heading:   heading,
				Text:      text,
				CharStart: blockStart,
				CharEnd:   blockEnd,
			})
		}
		block = nil
		blockStart = -1
	}

	offset := 0
	for _, line := range lines {
		lineStart := offset
		offset += len([]rune(line))
		lineTrimmed := strings.TrimRight(line, "\r\n")

		if markdown {
			if h := headingRE.FindStringSubmatch(strings.TrimSpace(lineTrimmed)); h != nil {
				currentHeading = strings.TrimSpace(h[1])
			}
		}

		if blankRE.MatchString(lineTrimmed) {
			flush()
			continue
		}
		if blockStart == -1 {
			blockStart = lineStart
		}
		block = append(block, lineTrimmed)
		blockEnd = offset
	}
	flush()
	return paragraphs
}

func isMarkdown(filename string) bool {
	switch strings.ToLower(filepath.Ext(filename)) {
	case ".md", ".markdown":
		return true
	default:
		return false
	}
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	var lines []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			lines = append(lines, s[start:i+1])
			start = i + 1
		}
	}
	if start < len(s) {
		lines = append(lines, s[start:])
	}
	return lines
}

func stripMarkdown(s string) string {
	s = mdImageRE.ReplaceAllString(s, "$1")
	s = mdLinkRE.ReplaceAllString(s, "$1")
	s = mdBoldRE.ReplaceAllString(s, "")
	s = mdCodeRE.ReplaceAllString(s, "")
	s = mdQuoteRE.ReplaceAllString(s, "")
	s = mdListRE.ReplaceAllString(s, "")
	s = mdHeadRE.ReplaceAllString(s, "")
	return s
}

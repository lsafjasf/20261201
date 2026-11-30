// Package markdown splits Markdown source into comparable block units.
//
// Only the rules needed for paragraph-level comparison are implemented:
// fenced code blocks stay intact, list items are standalone blocks, and the
// remaining blocks are separated by blank lines.
package markdown

import "strings"

// Block is one comparable unit of a Markdown document.
type Block struct {
	ID      int    `json:"id"`
	Kind    string `json:"kind"`
	Text    string `json:"text"`
	Preview string `json:"preview"`
}

const previewRunes = 60

// Split parses Markdown source into ordered blocks.
func Split(source string) []Block {
	lines := strings.Split(strings.ReplaceAll(source, "\r\n", "\n"), "\n")
	raw := make([]string, 0, len(lines))

	var buf []string
	inFence := false
	fenceMarker := ""
	flush := func() {
		if len(buf) == 0 {
			return
		}
		joined := strings.TrimSpace(strings.Join(buf, "\n"))
		if joined != "" {
			raw = append(raw, joined)
		}
		buf = nil
	}

	for _, line := range lines {
		trimmed := strings.TrimLeft(line, " \t")
		if marker, ok := fenceDelim(trimmed); ok {
			if !inFence {
				flush()
				inFence = true
				fenceMarker = marker
				buf = append(buf, line)
				continue
			}
			if marker == fenceMarker {
				buf = append(buf, line)
				flush()
				inFence = false
				fenceMarker = ""
				continue
			}
		}
		if inFence {
			buf = append(buf, line)
			continue
		}
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		if isListItem(trimmed) {
			flush()
			raw = append(raw, strings.TrimSpace(line))
			continue
		}
		buf = append(buf, line)
	}
	flush()

	blocks := make([]Block, 0, len(raw))
	for i, text := range raw {
		blocks = append(blocks, Block{
			ID:      i,
			Kind:    classify(text),
			Text:    text,
			Preview: truncateRunes(strings.TrimSpace(text), previewRunes),
		})
	}
	return blocks
}

func fenceDelim(line string) (string, bool) {
	if strings.HasPrefix(line, "```") {
		return "```", true
	}
	if strings.HasPrefix(line, "~~~") {
		return "~~~", true
	}
	return "", false
}

func isListItem(line string) bool {
	if len(line) >= 2 && line[1] == ' ' && (line[0] == '-' || line[0] == '*' || line[0] == '+') {
		return true
	}
	if len(line) >= 3 && line[1] == '.' && line[2] == ' ' && line[0] >= '0' && line[0] <= '9' {
		return true
	}
	return false
}

func classify(text string) string {
	switch {
	case strings.HasPrefix(text, "```") || strings.HasPrefix(text, "~~~"):
		return "code"
	case strings.HasPrefix(text, "#"):
		return "heading"
	case isListItem(strings.TrimLeft(text, " \t")):
		return "list"
	case strings.HasPrefix(text, "> "):
		return "quote"
	default:
		return "paragraph"
	}
}

func truncateRunes(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return strings.TrimSpace(string(runes[:n])) + "…"
}

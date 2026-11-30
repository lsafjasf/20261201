package report

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

const markdownFormat = "sourced-report/v1"

var (
	paragraphMarker = regexp.MustCompile(`^<!-- paragraph:([A-Za-z0-9._-]+) -->$`)
	sourceHeading   = regexp.MustCompile(`^##\s+(?:来源|Sources)\s*$`)
	sourceEntry     = regexp.MustCompile(`^###\s+([0-9]+)\.\s*(.*)$`)
	fieldLine       = regexp.MustCompile(`^\s*[-*]\s+([^:：]+)[:：]\s*(.*)$`)
)

func ExportMarkdown(input *Report) (string, error) {
	if input == nil {
		return "", errors.New("报告不存在")
	}
	r := *input
	r.Paragraphs = append([]Paragraph(nil), input.Paragraphs...)
	r.Sources = append([]Source(nil), input.Sources...)
	sortSources(&r.Sources)
	Normalize(&r)

	titleJSON, err := json.Marshal(strings.TrimSpace(r.Title))
	if err != nil {
		return "", err
	}

	var out strings.Builder
	fmt.Fprintf(&out, "---\nreport-format: %s\ntitle: %s\n---\n\n", markdownFormat, titleJSON)
	fmt.Fprintf(&out, "# %s\n\n", oneLine(r.Title))
	for _, paragraph := range r.Paragraphs {
		if strings.TrimSpace(paragraph.Text) == "" {
			continue
		}
		fmt.Fprintf(&out, "<!-- paragraph:%s -->\n%s\n\n", paragraph.ID, strings.TrimSpace(paragraph.Text))
	}

	out.WriteString("## 来源\n\n")
	for _, src := range r.Sources {
		if src.Missing {
			fmt.Fprintf(&out, "### %d. ⚠️ %s\n", src.Number, MissingTitle)
			out.WriteString("- 状态: 缺失（正文引用了该编号，但未登记来源）\n\n")
			continue
		}
		fmt.Fprintf(&out, "### %d. %s\n", src.Number, oneLine(src.Title))
		writeSourceField(&out, "URL", src.URL)
		writeSourceField(&out, "作者", src.Author)
		writeSourceField(&out, "发布者", src.Publisher)
		writeSourceField(&out, "发布日期", src.PublishedAt)
		writeSourceField(&out, "访问日期", src.AccessedAt)
		writeSourceField(&out, "备注", src.Note)
		out.WriteString("\n")
	}
	return strings.TrimRight(out.String(), "\n") + "\n", nil
}

func writeSourceField(out *strings.Builder, label, value string) {
	value = oneLine(value)
	if value != "" {
		fmt.Fprintf(out, "- %s: %s\n", label, value)
	}
}

func oneLine(value string) string {
	value = strings.ReplaceAll(value, "\r\n", "\n")
	value = strings.ReplaceAll(value, "\r", "\n")
	return strings.Join(strings.Fields(value), " ")
}

func sortSources(sources *[]Source) {
	sorted := SortedSources(*sources)
	*sources = sorted
}

func ImportMarkdown(markdown string) (*Report, error) {
	markdown = strings.TrimPrefix(markdown, "\ufeff")
	markdown = strings.ReplaceAll(markdown, "\r\n", "\n")
	markdown = strings.ReplaceAll(markdown, "\r", "\n")
	if strings.TrimSpace(markdown) == "" {
		return nil, errors.New("Markdown 内容为空")
	}

	title, content := parseFrontmatter(markdown)
	lines := strings.Split(content, "\n")
	sourceStart := len(lines)
	for i, line := range lines {
		if sourceHeading.MatchString(strings.TrimSpace(line)) {
			sourceStart = i
		}
	}

	bodyLines := lines[:sourceStart]
	if title == "" {
		title = headingTitle(bodyLines)
	}
	bodyLines = removeTitleHeading(bodyLines, title)
	paragraphs := parseParagraphs(bodyLines)
	sources := parseSources(lines[sourceStart:])

	if strings.TrimSpace(title) == "" {
		title = "导入的来源报告"
	}
	r := &Report{
		ID:         NewID("report"),
		Title:      oneLine(title),
		Paragraphs: paragraphs,
		Sources:    sources,
	}
	Normalize(r)
	r.Title = oneLine(r.Title)
	return r, nil
}

func parseFrontmatter(markdown string) (string, string) {
	if !strings.HasPrefix(markdown, "---\n") {
		return "", markdown
	}
	rest := markdown[len("---\n"):]
	end := strings.Index(rest, "\n---\n")
	if end < 0 {
		if strings.HasSuffix(rest, "\n---") {
			end = len(rest) - len("\n---")
		} else {
			return "", markdown
		}
	}
	header := rest[:end]
	content := ""
	if end+len("\n---\n") <= len(rest) {
		content = rest[end+len("\n---\n"):]
	}
	title := ""
	for _, line := range strings.Split(header, "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok || strings.TrimSpace(key) != "title" {
			continue
		}
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if strings.HasPrefix(value, `"`) {
			_ = json.Unmarshal([]byte(value), &title)
		} else {
			title = value
		}
	}
	return title, content
}

func headingTitle(lines []string) string {
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "<!--") {
			continue
		}
		if strings.HasPrefix(line, "# ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "# "))
		}
		break
	}
	return ""
}

func removeTitleHeading(lines []string, title string) []string {
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "<!--") {
			continue
		}
		if strings.HasPrefix(trimmed, "# ") && strings.TrimSpace(strings.TrimPrefix(trimmed, "# ")) == title {
			return append(append([]string(nil), lines[:i]...), lines[i+1:]...)
		}
		break
	}
	return lines
}

func parseParagraphs(lines []string) []Paragraph {
	paragraphs := make([]Paragraph, 0)
	currentID := ""
	var current []string
	flush := func() {
		text := strings.TrimSpace(strings.Join(current, "\n"))
		if text != "" {
			paragraphs = append(paragraphs, Paragraph{ID: currentID, Text: text})
		}
		current = nil
		currentID = ""
	}

	hasMarkers := false
	for _, line := range lines {
		if paragraphMarker.MatchString(strings.TrimSpace(line)) {
			hasMarkers = true
			break
		}
	}
	if !hasMarkers {
		for _, block := range splitParagraphBlocks(strings.Join(lines, "\n")) {
			paragraphs = append(paragraphs, Paragraph{Text: block})
		}
		return paragraphs
	}

	for _, line := range lines {
		match := paragraphMarker.FindStringSubmatch(strings.TrimSpace(line))
		if len(match) == 2 {
			flush()
			currentID = match[1]
			continue
		}
		current = append(current, line)
	}
	flush()
	return paragraphs
}

func splitParagraphBlocks(body string) []string {
	lines := strings.Split(body, "\n")
	var blocks []string
	var current []string
	flush := func() {
		text := strings.TrimSpace(strings.Join(current, "\n"))
		if text != "" {
			blocks = append(blocks, text)
		}
		current = nil
	}
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		current = append(current, line)
	}
	flush()
	return blocks
}

func parseSources(lines []string) []Source {
	var sources []Source
	var current *Source
	flush := func() {
		if current == nil {
			return
		}
		if trimMarker(current.Title) == MissingTitle {
			current.Title = MissingTitle
			current.Missing = true
		}
		sources = append(sources, *current)
		current = nil
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if match := sourceEntry.FindStringSubmatch(trimmed); len(match) == 3 {
			flush()
			number, _ := strconv.Atoi(match[1])
			current = &Source{
				ID:     NewID("src"),
				Number: number,
				Title:  strings.TrimSpace(match[2]),
			}
			continue
		}
		if current == nil {
			continue
		}
		match := fieldLine.FindStringSubmatch(line)
		if len(match) != 3 {
			continue
		}
		key := strings.TrimSpace(match[1])
		value := strings.TrimSpace(match[2])
		switch strings.ToLower(key) {
		case "url", "链接":
			current.URL = value
		case "作者", "author":
			current.Author = value
		case "发布者", "publisher":
			current.Publisher = value
		case "发布日期", "published", "publishedat":
			current.PublishedAt = value
		case "访问日期", "accessed", "accessedat":
			current.AccessedAt = value
		case "备注", "note":
			current.Note = value
		case "状态", "status":
			if strings.Contains(value, "缺失") || strings.EqualFold(value, "missing") {
				current.Missing = true
			}
		}
	}
	flush()
	return sources
}

func trimMarker(title string) string {
	title = strings.TrimSpace(title)
	title = strings.TrimPrefix(title, "⚠️")
	title = strings.TrimPrefix(title, "⚠")
	title = strings.TrimSpace(title)
	title = strings.TrimPrefix(title, "**")
	title = strings.TrimSuffix(title, "**")
	return strings.TrimSpace(title)
}

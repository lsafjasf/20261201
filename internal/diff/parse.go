package diff

import (
	"regexp"
	"strings"

	"policy-diff/internal/store"
)

var headerPatterns = []*regexp.Regexp{
	regexp.MustCompile(`^第[一二三四五六七八九十百千万零〇0-9]+条`),
	regexp.MustCompile(`^[一二三四五六七八九十百]+、`),
	regexp.MustCompile(`^\d+[.、]`),
}

// clauseHeader 返回行首的条号；无条号时返回空串。
func clauseHeader(line string) string {
	for _, re := range headerPatterns {
		if loc := re.FindString(line); loc != "" {
			return loc
		}
	}
	return ""
}

// SplitClauses 把制度原文拆成导语与有序条款。
// 条号行开启新条款，其后的非条号行并入当前条款；
// 条号之前的导语（如文件标题）作为 preamble 返回，不参与条款对照。
func SplitClauses(content string) (preamble string, clauses []store.Clause) {
	var current *store.Clause
	var preambleLines []string

	flush := func() {
		if current != nil && strings.TrimSpace(current.Text) != "" {
			clauses = append(clauses, *current)
		}
		current = nil
	}

	for _, raw := range strings.Split(content, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if header := clauseHeader(line); header != "" {
			flush()
			current = &store.Clause{
				Number: header,
				Index:  len(clauses),
				Text:   line,
			}
			continue
		}
		if current == nil {
			preambleLines = append(preambleLines, line)
			continue
		}
		current.Text += "\n" + line
	}
	flush()

	for i := range clauses {
		clauses[i].Index = i
	}
	return strings.Join(preambleLines, "\n"), clauses
}

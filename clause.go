package main

import (
	"regexp"
	"strings"
	"time"
)

var (
	reDateYMD  = regexp.MustCompile(`(\d{4})年(\d{1,2})月(\d{1,2})日?`)
	reDateDash = regexp.MustCompile(`(\d{4})-(\d{1,2})-(\d{1,2})`)
	reYearMon  = regexp.MustCompile(`(\d{4})年(\d{1,2})月`)
	reRecent   = regexp.MustCompile(`最近\s*(\d+)\s*(天|周|个?月)`)
	reHashTag  = regexp.MustCompile(`#([^\s#，。；]+)`)
	reFieldKV  = regexp.MustCompile(`^([^\s为是：:]{1,8})[为是：:]\s*(.+)$`)
)

// parseClause 把一个条件子句解析为条件节点。
// 未识别字段会生成保留原字段名的节点，由 Validate 标记并阻止应用。
func (m *MockModel) parseClause(text string, p *parser) *Node {
	text = strings.Trim(text, " 　。；;，")
	text = strings.TrimPrefix(text, "的")
	if text == "" {
		return &Node{Type: "group", Op: "and"}
	}
	if n := m.parseDateClause(text, p); n != nil {
		return n
	}
	if n := m.parseTagClause(text); n != nil {
		return n
	}
	if n := m.parseAuthorClause(text); n != nil {
		return n
	}
	if n := m.parseGenericKV(text); n != nil {
		return n
	}
	return m.parseBareWord(text, p)
}

func fmtDate(t time.Time) string { return t.Format("2006-01-02") }

// parseDateClause 处理日期子句：之后/之前/区间/最近N天/去年/今年/某月。
func (m *MockModel) parseDateClause(text string, p *parser) *Node {
	now := m.Now
	if now.IsZero() {
		now = time.Now()
	}
	isDateCtx := strings.Contains(text, "日期") || strings.Contains(text, "时间") ||
		strings.Contains(text, "最近") || strings.Contains(text, "去年") ||
		strings.Contains(text, "今年") || reDateYMD.MatchString(text) ||
		reDateDash.MatchString(text) || reYearMon.MatchString(text)
	if !isDateCtx {
		return nil
	}

	if mm := reRecent.FindStringSubmatch(text); mm != nil {
		n := atoi(mm[1])
		days := n
		switch {
		case strings.HasPrefix(mm[2], "周"):
			days = n * 7
		case strings.Contains(mm[2], "月"):
			days = n * 30
		}
		return &Node{Type: "condition", Field: "date", Op: "after",
			Value: fmtDate(now.AddDate(0, 0, -days))}
	}
	if strings.Contains(text, "最近") {
		id := p.ambID("recent", "days")
		choice := p.clar[id]
		p.ambs = append(p.ambs, Ambiguity{
			ID: id, Kind: "recent_days",
			Question: "“最近”指多长时间？",
			Options: []Option{{Label: "最近 7 天", Value: "7"},
				{Label: "最近 30 天", Value: "30"}, {Label: "最近 90 天", Value: "90"}},
		})
		if choice == "" {
			choice = "7"
		}
		return &Node{Type: "condition", Field: "date", Op: "after",
			Value: fmtDate(now.AddDate(0, 0, -atoi(choice)))}
	}
	if strings.Contains(text, "去年") {
		y := now.Year() - 1
		return dateBetween(time.Date(y, 1, 1, 0, 0, 0, 0, time.Local),
			time.Date(y, 12, 31, 0, 0, 0, 0, time.Local))
	}
	if strings.Contains(text, "今年") {
		y := now.Year()
		return dateBetween(time.Date(y, 1, 1, 0, 0, 0, 0, time.Local),
			time.Date(y, 12, 31, 0, 0, 0, 0, time.Local))
	}

	dates := findDates(text)
	if len(dates) >= 2 && (strings.Contains(text, "到") || strings.Contains(text, "至")) {
		return dateBetween(dates[0], dates[1])
	}
	if len(dates) == 0 {
		if mm := reYearMon.FindStringSubmatch(text); mm != nil {
			y, mo := atoi(mm[1]), time.Month(atoi(mm[2]))
			first := time.Date(y, mo, 1, 0, 0, 0, 0, time.Local)
			last := first.AddDate(0, 1, -1)
			return dateBetween(first, last)
		}
		return nil
	}
	d := dates[0]
	switch {
	case strings.Contains(text, "之后") || strings.Contains(text, "以后") || strings.Contains(text, "晚于"):
		return &Node{Type: "condition", Field: "date", Op: "after", Value: fmtDate(d)}
	case strings.Contains(text, "之前") || strings.Contains(text, "以前") || strings.Contains(text, "早于"):
		return &Node{Type: "condition", Field: "date", Op: "before", Value: fmtDate(d)}
	}
	return &Node{Type: "condition", Field: "date", Op: "on", Value: fmtDate(d)}
}

func dateBetween(a, b time.Time) *Node {
	return &Node{Type: "condition", Field: "date", Op: "between",
		Value: fmtDate(a), ValueTo: fmtDate(b)}
}

func findDates(text string) []time.Time {
	var out []time.Time
	for _, mm := range reDateYMD.FindAllStringSubmatch(text, -1) {
		out = append(out, time.Date(atoi(mm[1]), time.Month(atoi(mm[2])), atoi(mm[3]), 0, 0, 0, 0, time.Local))
	}
	for _, mm := range reDateDash.FindAllStringSubmatch(text, -1) {
		out = append(out, time.Date(atoi(mm[1]), time.Month(atoi(mm[2])), atoi(mm[3]), 0, 0, 0, 0, time.Local))
	}
	return out
}

// parseTagClause 处理 “#标签” 与 “标签为/包含 X”。
func (m *MockModel) parseTagClause(text string) *Node {
	if mm := reHashTag.FindStringSubmatch(text); mm != nil {
		return &Node{Type: "condition", Field: "tag", Op: "contains", Value: mm[1]}
	}
	if strings.Contains(text, "标签") || strings.HasPrefix(text, "包含") {
		v := text
		for _, pre := range []string{"标签包含", "标签为", "标签是", "标签：", "标签:", "标签", "包含"} {
			v = strings.TrimPrefix(v, pre)
		}
		v = strings.Trim(strings.TrimSpace(v), "“”\"'")
		if v != "" {
			return &Node{Type: "condition", Field: "tag", Op: "contains", Value: v}
		}
	}
	return nil
}

// parseAuthorClause 处理 “作者为 X” / “X 写的” / “X 的资料”。
func (m *MockModel) parseAuthorClause(text string) *Node {
	for _, pre := range []string{"作者为", "作者是", "作者：", "作者:", "作者"} {
		if strings.HasPrefix(text, pre) {
			v := strings.Trim(strings.TrimSpace(strings.TrimPrefix(text, pre)), "“”\"'")
			if v != "" {
				return &Node{Type: "condition", Field: "author", Op: "equals", Value: v}
			}
		}
	}
	if strings.HasSuffix(text, "写的") {
		v := strings.TrimSuffix(text, "写的")
		if v != "" {
			return &Node{Type: "condition", Field: "author", Op: "equals", Value: v}
		}
	}
	for _, suf := range []string{"的资料", "的文章", "的文档", "的帖子"} {
		if strings.HasSuffix(text, suf) {
			v := strings.TrimSuffix(text, suf)
			if v != "" {
				return &Node{Type: "condition", Field: "author", Op: "equals", Value: v}
			}
		}
	}
	return nil
}

// parseGenericKV 处理 “字段为值”；字段不在支持列表时保留原名，
// 作为未识别字段阻止应用。
func (m *MockModel) parseGenericKV(text string) *Node {
	mm := reFieldKV.FindStringSubmatch(text)
	if mm == nil {
		return nil
	}
	field, value := mm[1], strings.TrimSpace(mm[2])
	switch field {
	case "标签":
		return &Node{Type: "condition", Field: "tag", Op: "contains", Value: value}
	case "作者":
		return &Node{Type: "condition", Field: "author", Op: "equals", Value: value}
	case "日期", "时间":
		return &Node{Type: "condition", Field: "date", Op: "on", Value: value}
	}
	return &Node{Type: "condition", Field: field, Op: "equals", Value: value}
}

// parseBareWord 处理裸词：命中语料中的标签/作者；两者皆中时产生歧义。
func (m *MockModel) parseBareWord(text string, p *parser) *Node {
	word := strings.Trim(text, " ")
	isTag, isAuthor := m.knownTag(word), m.knownAuthor(word)
	switch {
	case isTag && isAuthor:
		id := p.ambID("field", word)
		choice := p.clar[id]
		p.ambs = append(p.ambs, Ambiguity{
			ID: id, Kind: "field",
			Question: "“" + word + "” 指作者还是标签？",
			Options:  []Option{{Label: "作者", Value: "author"}, {Label: "标签", Value: "tag"}},
		})
		if choice == "tag" {
			return &Node{Type: "condition", Field: "tag", Op: "contains", Value: word}
		}
		return &Node{Type: "condition", Field: "author", Op: "equals", Value: word}
	case isTag:
		return &Node{Type: "condition", Field: "tag", Op: "contains", Value: word}
	case isAuthor:
		return &Node{Type: "condition", Field: "author", Op: "equals", Value: word}
	}
	return &Node{Type: "condition", Field: word, Op: "equals", Value: word}
}

func (m *MockModel) knownTag(w string) bool {
	for _, d := range m.Docs {
		for _, t := range d.Tags {
			if strings.EqualFold(t, w) {
				return true
			}
		}
	}
	return false
}

func (m *MockModel) knownAuthor(w string) bool {
	for _, d := range m.Docs {
		if strings.EqualFold(d.Author, w) {
			return true
		}
	}
	return false
}

func atoi(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return n
		}
		n = n*10 + int(r-'0')
	}
	return n
}

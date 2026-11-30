package main

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// MockModel is a deterministic, local stand-in for an LLM. It turns a
// natural-language question into field mappings plus a query plan.
type MockModel struct{}

type PlanResponse struct {
	Question string         `json:"question"`
	Mappings []FieldMapping `json:"mappings"`
	Plan     *QueryPlan     `json:"plan"`
	Warnings []string       `json:"warnings,omitempty"`
}

var aggKeywords = []struct {
	kw   string
	fn   string
	name string
}{
	{"总和", "sum", "总和"}, {"求和", "sum", "总和"}, {"合计", "sum", "总和"},
	{"平均", "avg", "平均值"}, {"均值", "avg", "平均值"},
	{"最大", "max", "最大值"}, {"最高", "max", "最大值"},
	{"最小", "min", "最小值"}, {"最低", "min", "最小值"},
}

var countKeywords = []string{"多少", "数量", "行数", "计数", "几条", "统计"}

var cmpOps = []struct {
	kw string
	op string
}{
	{"大于等于", ">="}, {"不低于", ">="}, {"至少", ">="},
	{"小于等于", "<="}, {"不超过", "<="}, {"至多", "<="},
	{"大于", ">"}, {"超过", ">"}, {"高于", ">"},
	{"小于", "<"}, {"低于", "<"},
	{"不等于", "!="},
	{"等于", "="},
	{"包含", "contains"}, {"含有", "contains"},
}

var (
	groupRe = regexp.MustCompile(`(?:每个|各个|各|按照|按)([^，,。.;；\s的]+)`)
	limitRe = regexp.MustCompile(`(?:前|top|TOP)\s*(\d+)`)
	descRe  = regexp.MustCompile(`降序|从高到低`)
	ascRe   = regexp.MustCompile(`升序|从低到高`)
)

var clauseFillers = []string{"只要", "其中", "并且", "而且", "且", "筛选出", "筛选", "查询", "统计", "列出", "看看", "帮我"}

func (MockModel) Analyze(question string, ds *Dataset) *PlanResponse {
	resp := &PlanResponse{Question: question, Plan: &QueryPlan{}}
	mapped := map[string]bool{}

	resolve := func(term string) (string, bool) {
		term = strings.TrimSpace(term)
		if term == "" {
			return "", false
		}
		if col, ok := bestColumnMatch(term, ds); ok {
			if !mapped[term] {
				resp.Mappings = append(resp.Mappings, FieldMapping{Term: term, Column: col, Found: true})
				mapped[term] = true
			}
			return col, true
		}
		if !mapped[term] {
			resp.Mappings = append(resp.Mappings, FieldMapping{Term: term, Column: term, Found: false})
			mapped[term] = true
			resp.Warnings = append(resp.Warnings,
				"无法将「"+term+"」映射到任何列，执行将停止。可用列: "+strings.Join(ds.ColumnNames(), ", "))
		}
		return term, false
	}

	aggField := ""
	// 1. Aggregation keyword, e.g. "销售额的总和" / "平均价格".
	for _, ak := range aggKeywords {
		if strings.Contains(question, ak.kw) {
			aggField = extractAggField(question, ak.kw)
			col, _ := resolve(aggField)
			resp.Plan.Aggregations = append(resp.Plan.Aggregations, Aggregation{
				Func: ak.fn, Column: col, Alias: aggField + ak.name,
			})
			break
		}
	}
	// 2. Count-style questions.
	if len(resp.Plan.Aggregations) == 0 {
		for _, kw := range countKeywords {
			if strings.Contains(question, kw) {
				resp.Plan.Aggregations = append(resp.Plan.Aggregations,
					Aggregation{Func: "count", Alias: "数量"})
				break
			}
		}
	}
	// 3. Group by, e.g. "每个城市" / "按类别".
	if m := groupRe.FindStringSubmatch(question); m != nil {
		term := m[1]
		if col, ok := prefixColumnMatch(term, ds); ok {
			term = col
		}
		if term != aggField {
			col, _ := resolve(term)
			resp.Plan.GroupBy = append(resp.Plan.GroupBy, col)
		}
	}
	// 4. Filters, clause by clause.
	for _, clause := range splitClauses(question) {
		clause = stripFillers(clause)
		if f, ok := parseFilterClause(clause); ok {
			if f.term == aggField || f.term == "" {
				continue
			}
			col, _ := resolve(f.term)
			resp.Plan.Filters = append(resp.Plan.Filters, Filter{Column: col, Op: f.op, Value: f.value})
		}
	}
	// 4b. Value spotting: "服装类有多少条" implies 类别=服装.
	resp.Plan.Filters = append(resp.Plan.Filters, spotValueFilters(question, ds, resp.Plan)...)
	// 5. Ordering + limit.
	if descRe.MatchString(question) || ascRe.MatchString(question) {
		resp.Plan.OrderDesc = descRe.MatchString(question)
		if len(resp.Plan.Aggregations) > 0 {
			resp.Plan.OrderBy = resp.Plan.Aggregations[0].Alias
		}
	}
	if m := limitRe.FindStringSubmatch(question); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil {
			resp.Plan.Limit = n
		}
	}
	return resp
}

// splitClauses breaks a question on punctuation, rune-safely.
func splitClauses(q string) []string {
	return strings.FieldsFunc(q, func(r rune) bool {
		return strings.ContainsRune("，,。.;；、\n", r)
	})
}

func stripFillers(s string) string {
	s = strings.TrimSpace(s)
	changed := true
	for changed {
		changed = false
		for _, f := range clauseFillers {
			if strings.HasPrefix(s, f) {
				s = strings.TrimSpace(strings.TrimPrefix(s, f))
				changed = true
			}
		}
	}
	return s
}

type parsedFilter struct {
	term  string
	op    string
	value string
}

var numRe = regexp.MustCompile(`^-?\d+(?:\.\d+)?`)

// parseFilterClause parses "客户年龄大于30" / "类别为服装" / "名称包含苹果".
func parseFilterClause(clause string) (parsedFilter, bool) {
	var pf parsedFilter
	for _, co := range cmpOps {
		idx := strings.Index(clause, co.kw)
		if idx <= 0 {
			continue
		}
		term := strings.TrimSpace(clause[:idx])
		rest := strings.TrimSpace(clause[idx+len(co.kw):])
		rest = strings.TrimSuffix(rest, "的")
		if rest == "" {
			continue
		}
		if co.op == "contains" || co.op == "=" || co.op == "!=" {
			pf = parsedFilter{term: term, op: co.op, value: rest}
		} else {
			m := numRe.FindString(rest)
			if m == "" {
				continue
			}
			pf = parsedFilter{term: term, op: co.op, value: m}
		}
		return pf, true
	}
	// "X为Y" / "X是Y" patterns, kept separate to avoid matching "但是" etc.
	for _, kw := range []string{"为", "是"} {
		idx := strings.Index(clause, kw)
		if idx <= 0 {
			continue
		}
		term := strings.TrimSpace(clause[:idx])
		rest := strings.TrimSuffix(strings.TrimSpace(clause[idx+len(kw):]), "的")
		if term == "" || rest == "" || len([]rune(term)) > 12 {
			continue
		}
		return parsedFilter{term: term, op: "=", value: rest}, true
	}
	return pf, false
}

// extractAggField finds the column term adjacent to an aggregation keyword:
// "每个城市的销售额总和" -> "销售额"; "平均价格" -> "价格".
func extractAggField(question, kw string) string {
	idx := strings.Index(question, kw)
	if idx < 0 {
		return ""
	}
	left := question[:idx]
	if cut := lastRuneIndex(left, "，,。.;； 的"); cut >= 0 {
		_, w := utf8.DecodeRuneInString(left[cut:])
		left = left[cut+w:]
	}
	left = stripGroupPrefix(strings.TrimSpace(left))
	if left != "" {
		return left
	}
	right := strings.TrimPrefix(question[idx+len(kw):], "的")
	if cut := strings.IndexAny(right, "，,。.;； "); cut >= 0 {
		right = right[:cut]
	}
	return stripGroupPrefix(strings.TrimSpace(right))
}

func stripGroupPrefix(s string) string {
	for _, p := range []string{"每个", "各个", "各", "按照", "按"} {
		if strings.HasPrefix(s, p) {
			return strings.TrimPrefix(s, p)
		}
	}
	return s
}

func lastRuneIndex(s, chars string) int {
	last := -1
	for i, r := range s {
		if strings.ContainsRune(chars, r) {
			last = i
		}
	}
	return last
}

// spotValueFilters scans the question for known cell values of string
// columns (with modest cardinality) and turns hits into "=" filters.
func spotValueFilters(question string, ds *Dataset, plan *QueryPlan) []Filter {
	filtered := map[string]bool{}
	grouped := map[string]bool{}
	for _, f := range plan.Filters {
		filtered[f.Column] = true
	}
	for _, g := range plan.GroupBy {
		grouped[g] = true
	}
	var out []Filter
	for ci, col := range ds.Columns {
		if col.Type != "string" || filtered[col.Name] || grouped[col.Name] {
			continue
		}
		seen := map[string]bool{}
		distinct := 0
		for _, row := range ds.Rows {
			v := row[ci]
			if !seen[v] {
				seen[v] = true
				distinct++
			}
		}
		if distinct > 50 {
			continue
		}
		for v := range seen {
			if len([]rune(v)) >= 2 && strings.Contains(question, v) {
				out = append(out, Filter{Column: col.Name, Op: "=", Value: v})
				break
			}
		}
	}
	return out
}

// bestColumnMatch finds the column a term refers to: exact match first,
// then containment in either direction (longest column name wins).
func bestColumnMatch(term string, ds *Dataset) (string, bool) {
	for _, c := range ds.Columns {
		if strings.EqualFold(c.Name, term) {
			return c.Name, true
		}
	}
	best := ""
	for _, c := range ds.Columns {
		if strings.Contains(c.Name, term) || strings.Contains(term, c.Name) {
			if len(c.Name) > len(best) {
				best = c.Name
			}
		}
	}
	if best != "" {
		return best, true
	}
	return "", false
}

// prefixColumnMatch finds the shortest leading runes of term that exactly
// name a column, e.g. "城市销售额" -> "城市".
func prefixColumnMatch(term string, ds *Dataset) (string, bool) {
	runes := []rune(term)
	for i := 1; i <= len(runes); i++ {
		prefix := string(runes[:i])
		for _, c := range ds.Columns {
			if c.Name == prefix {
				return c.Name, true
			}
		}
	}
	return "", false
}

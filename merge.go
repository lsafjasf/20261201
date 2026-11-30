package main

import (
	"sort"
	"strings"
	"unicode"
)

// 本地 mock 模型：用确定性规则模拟“模型”对资料的分组、去重与冲突识别。

var groupKeywords = map[string][]string{
	GroupGoal:       {"目标", "旨在", "计划", "希望", "预期", "达成", "goal", "aim"},
	GroupConclusion: {"结论", "因此", "所以", "表明", "证明", "综上", "conclusion", "therefore"},
	GroupRisk:       {"风险", "隐患", "可能", "担心", "威胁", "不确定因素", "risk", "may fail"},
	GroupPending:    {"待确认", "待定", "需要确认", "待核实", "尚不明确", "未知", "tbd", "tbc"},
}

// splitStatements 把资料文本切成独立陈述（按行与句读）。
func splitStatements(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		line = strings.TrimLeft(line, "-*•·0123456789.、) ")
		if line == "" {
			continue
		}
		fields := strings.FieldsFunc(line, func(r rune) bool {
			return r == '。' || r == '；' || r == ';' || r == '！' || r == '？'
		})
		for _, f := range fields {
			if s := strings.TrimSpace(f); s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}

// classify 按关键词命中数分组，无命中时默认待确认事项。
func classify(stmt string) string {
	lower := strings.ToLower(stmt)
	best, bestScore := GroupPending, 0
	for _, g := range groupOrder {
		score := 0
		for _, kw := range groupKeywords[g] {
			if strings.Contains(lower, kw) {
				score++
			}
		}
		if score > bestScore {
			best, bestScore = g, score
		}
	}
	return best
}

// normalize 用于“相同事实”判定的归一化。
func normalize(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// bigrams 生成字符二元组集合，用于相似度估算。
func bigrams(s string) map[string]bool {
	runes := []rune(normalize(s))
	set := make(map[string]bool, len(runes))
	for i := 0; i+1 < len(runes); i++ {
		set[string(runes[i:i+2])] = true
	}
	if len(runes) == 1 {
		set[string(runes)] = true
	}
	return set
}

func jaccard(a, b map[string]bool) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	inter := 0
	for k := range a {
		if b[k] {
			inter++
		}
	}
	return float64(inter) / float64(len(a)+len(b)-inter)
}

const conflictThreshold = 0.45 // 相似但不相同 → 视为冲突表述

// MergeReport 记录一次合并逐条陈述的处理结果，供页面展示。
type MergeReport struct {
	Added      []string `json:"added"`
	Deduped    []string `json:"deduped"`
	Conflicted []string `json:"conflicted"`
	Skipped    []string `json:"skipped"` // 命中已锁定段落，未更新
}

// mergeMaterial 把一份新资料合并进项目，只更新未锁定段落。
func (p *Project) mergeMaterial(source, text string) *MergeReport {
	report := &MergeReport{}
	for _, stmt := range splitStatements(text) {
		p.mergeStatement(source, stmt, report)
	}
	sort.SliceStable(p.Items, func(i, j int) bool {
		return groupIndex(p.Items[i].Group) < groupIndex(p.Items[j].Group)
	})
	return report
}

// mergeStatement 合并单条陈述：锁定段落不更新，相同事实去重，相似表述记为冲突。
func (p *Project) mergeStatement(source, stmt string, report *MergeReport) {
	group := classify(stmt)
	norm := normalize(stmt)
	grams := bigrams(stmt)

	var same, similar *Item
	similarScore := 0.0
	for i := range p.Items {
		it := &p.Items[i]
		if it.Locked {
			// 命中锁定段落（相同或冲突）时不更新，直接跳过。
			if normalize(it.Text) == norm || jaccard(grams, bigrams(it.Text)) >= conflictThreshold {
				report.Skipped = append(report.Skipped, stmt)
				return
			}
			continue
		}
		if it.Group != group {
			continue
		}
		if normalize(it.Text) == norm {
			same = it
			break
		}
		if s := jaccard(grams, bigrams(it.Text)); s >= conflictThreshold && s > similarScore {
			similar, similarScore = it, s
		}
	}

	switch {
	case same != nil:
		if !contains(same.Sources, source) {
			same.Sources = append(same.Sources, source)
		}
		report.Deduped = append(report.Deduped, stmt)
	case similar != nil:
		similar.Variants = upsertVariant(similar.Variants, stmt, source)
		report.Conflicted = append(report.Conflicted, stmt)
	default:
		p.Items = append(p.Items, Item{
			ID:      p.newItemID(),
			Group:   group,
			Text:    stmt,
			Sources: []string{source},
		})
		report.Added = append(report.Added, stmt)
	}
}

func upsertVariant(vs []Variant, text, source string) []Variant {
	for i := range vs {
		if normalize(vs[i].Text) == normalize(text) {
			if !contains(vs[i].Sources, source) {
				vs[i].Sources = append(vs[i].Sources, source)
			}
			return vs
		}
	}
	return append(vs, Variant{Text: text, Sources: []string{source}})
}

func contains(ss []string, s string) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}

func groupIndex(g string) int {
	for i, x := range groupOrder {
		if x == g {
			return i
		}
	}
	return len(groupOrder)
}

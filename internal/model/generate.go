package model

import (
	"fmt"
	"strings"

	"policy-diff/internal/store"
)

// ChangeItem 是送入模型的单条变化信息。
type ChangeItem struct {
	Type      store.ChangeType `json:"type"`
	OldNumber string           `json:"oldNumber,omitempty"`
	NewNumber string           `json:"newNumber,omitempty"`
	OldText   string           `json:"oldText,omitempty"`
	NewText   string           `json:"newText,omitempty"`
}

// ExplainInput 是一组变化的说明请求。
type ExplainInput struct {
	GroupType    store.ChangeType `json:"groupType"`
	Items        []ChangeItem     `json:"items"`
	AddedTerms   []string         `json:"addedTerms,omitempty"`
	RemovedTerms []string         `json:"removedTerms,omitempty"`
}

// ExplainResult 是模型返回的简短说明。
type ExplainResult struct {
	Title       string `json:"title"`
	Summary     string `json:"summary"`
	Explanation string `json:"explanation"`
}

// BuildInput 从对照结果与分组中构造模型输入。
func BuildInput(pairs []store.DiffPair, group store.Group) ExplainInput {
	input := ExplainInput{GroupType: group.Type}
	seenAdd, seenDel := map[string]bool{}, map[string]bool{}

	for _, idx := range group.PairIndex {
		pair := pairs[idx]
		item := ChangeItem{Type: pair.Type}
		if pair.Old != nil {
			item.OldNumber = pair.Old.Number
			item.OldText = pair.Old.Text
		}
		if pair.New != nil {
			item.NewNumber = pair.New.Number
			item.NewText = pair.New.Text
		}
		input.Items = append(input.Items, item)

		for _, seg := range pair.NewSegs {
			if !seg.Equal && !seenAdd[seg.Text] {
				seenAdd[seg.Text] = true
				input.AddedTerms = append(input.AddedTerms, seg.Text)
			}
		}
		for _, seg := range pair.OldSegs {
			if !seg.Equal && !seenDel[seg.Text] {
				seenDel[seg.Text] = true
				input.RemovedTerms = append(input.RemovedTerms, seg.Text)
			}
		}
	}
	input.AddedTerms = filterTerms(input.AddedTerms)
	input.RemovedTerms = filterTerms(input.RemovedTerms)
	return input
}

func filterTerms(terms []string) []string {
	var out []string
	for _, term := range terms {
		term = strings.TrimSpace(term)
		if len([]rune(term)) < 2 || len([]rune(term)) > 12 {
			continue
		}
		out = append(out, term)
		if len(out) == 3 {
			break
		}
	}
	return out
}

// Generate 是本地 mock 模型的说明生成逻辑，
// 与远端模型保持相同的输入输出约定，可整体替换为真实模型。
func Generate(input ExplainInput) ExplainResult {
	switch input.GroupType {
	case store.ChangeAdded:
		return genAdded(input)
	case store.ChangeDeleted:
		return genDeleted(input)
	default:
		return genModified(input)
	}
}

func clauseRef(item ChangeItem) string {
	switch {
	case item.NewNumber != "":
		return item.NewNumber
	case item.OldNumber != "":
		return item.OldNumber
	default:
		return "无编号条款"
	}
}

func refsOf(input ExplainInput) []string {
	refs := make([]string, 0, len(input.Items))
	for _, item := range input.Items {
		refs = append(refs, clauseRef(item))
	}
	return refs
}

func gist(text string) string {
	runes := []rune(strings.ReplaceAll(text, "\n", " "))
	if len(runes) <= 28 {
		return string(runes)
	}
	return string(runes[:28]) + "…"
}

func genAdded(input ExplainInput) ExplainResult {
	refs := refsOf(input)
	res := ExplainResult{Title: "新增条款说明"}
	res.Summary = fmt.Sprintf("本组新增 %d 条条款（%s），新制度在原有框架上补充了相应要求。",
		len(input.Items), strings.Join(refs, "、"))

	var b strings.Builder
	b.WriteString(fmt.Sprintf("新制度新增 %d 条条款（%s）。", len(input.Items), strings.Join(refs, "、")))
	for _, item := range input.Items {
		b.WriteString(fmt.Sprintf("%s明确：%s；", clauseRef(item), gist(item.NewText)))
	}
	if len(input.AddedTerms) > 0 {
		b.WriteString("重点关注新增表述：" + strings.Join(input.AddedTerms, "、") + "。")
	}
	b.WriteString("建议对照执行口径与岗位职责，确认新增要求已落实。")
	res.Explanation = b.String()
	return res
}

func genDeleted(input ExplainInput) ExplainResult {
	refs := refsOf(input)
	res := ExplainResult{Title: "删除条款说明"}
	res.Summary = fmt.Sprintf("本组删除 %d 条条款（%s），相关要求在新制度中不再保留。",
		len(input.Items), strings.Join(refs, "、"))

	var b strings.Builder
	b.WriteString(fmt.Sprintf("新制度删除 %d 条条款（%s）。", len(input.Items), strings.Join(refs, "、")))
	for _, item := range input.Items {
		b.WriteString(fmt.Sprintf("原%s规定：%s；", clauseRef(item), gist(item.OldText)))
	}
	b.WriteString("删除可能源于制度整合、要求废止或由其他条款承接，建议核实原规定是否仍需执行。")
	res.Explanation = b.String()
	return res
}

func genModified(input ExplainInput) ExplainResult {
	refs := refsOf(input)
	res := ExplainResult{Title: "表述变化说明"}
	res.Summary = fmt.Sprintf("本组 %d 条条款（%s）表述发生调整，核心要求保持承接关系。",
		len(input.Items), strings.Join(refs, "、"))

	var b strings.Builder
	b.WriteString(fmt.Sprintf("共 %d 条条款存在表述变化（%s）。", len(input.Items), strings.Join(refs, "、")))
	if len(input.RemovedTerms) > 0 {
		b.WriteString("删除/替换的表述包括：" + strings.Join(input.RemovedTerms, "、") + "；")
	}
	if len(input.AddedTerms) > 0 {
		b.WriteString("新增/替换后的表述包括：" + strings.Join(input.AddedTerms, "、") + "；")
	}
	for _, item := range input.Items {
		b.WriteString(fmt.Sprintf("%s由「%s」调整为「%s」；",
			clauseRef(item), gist(item.OldText), gist(item.NewText)))
	}
	b.WriteString("建议重点核对调整后的审批口径、适用范围与责任分工是否与实际流程一致。")
	res.Explanation = b.String()
	return res
}

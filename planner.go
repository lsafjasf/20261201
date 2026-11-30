package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

var (
	groupPattern       = regexp.MustCompile(`(?:按|按照|依照)\s*([^，,。；;并]+?)\s*(?:汇总|统计|求和|合计|计算|分组)`)
	valuePattern       = regexp.MustCompile(`(?:汇总|统计|求和|合计|计算)\s*(?:一下|下)?\s*([^，,。；;并]+)`)
	afterOfPattern     = regexp.MustCompile(`对\s*([^，,。；;并]+?)\s*(?:求和|汇总|统计|合计|计算)`)
	sharePattern       = regexp.MustCompile(`(?:占比|比例|百分比|份额)`)
	ambiguitySeparator = regexp.MustCompile(`[、和及与/]`)
	unsupportedPattern = regexp.MustCompile(`(?:平均|最大值|最小值|计数|去重|筛选|排序|删除|重命名)`)
)

type MockPlanner struct{}

func (MockPlanner) Plan(snapshot Snapshot, prompt string, answers map[string]string) PlanResult {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return invalidPlan("empty_prompt", "请输入表格操作需求", "")
	}
	if unsupportedPattern.MatchString(prompt) {
		return invalidPlan(
			"unsupported_operation",
			"本地 Mock 当前支持“按字段分组求和”并可附加“占比”列，请调整需求",
			"",
		)
	}

	numeric := numericColumns(snapshot)
	groupAnswer := strings.TrimSpace(answers["group_by"])
	valueAnswer := strings.TrimSpace(answers["value_column"])
	if groupAnswer != "" && columnIndex(snapshot.Columns, groupAnswer) < 0 {
		return invalidPlan(
			"column_not_found",
			fmt.Sprintf("分组列“%s”不存在，已停止生成预览", groupAnswer),
			"group_by",
		)
	}
	if valueAnswer != "" && columnIndex(snapshot.Columns, valueAnswer) < 0 {
		return invalidPlan(
			"column_not_found",
			fmt.Sprintf("汇总列“%s”不存在，已停止生成预览", valueAnswer),
			"value_column",
		)
	}

	groupRaw := extractGroupPhrase(prompt)
	valueRaw := extractValuePhrase(prompt)
	if groupAnswer != "" {
		groupRaw = groupAnswer
	}
	if valueAnswer != "" {
		valueRaw = valueAnswer
	}

	var groupMatches []string
	if groupRaw != "" {
		groupMatches, _ = matchedColumns(groupRaw, snapshot.Columns)
		if len(groupMatches) == 0 && groupAnswer == "" {
			return invalidPlan(
				"column_not_found",
				fmt.Sprintf("分组列“%s”不存在，已停止生成预览", groupRaw),
				"group_by",
			)
		}
	}
	if len(groupMatches) > 1 && groupAnswer == "" {
		return PlanResult{
			Status: "needs_input",
			Questions: []Question{{
				Key:     "group_by",
				Label:   "需求中出现了多个分组字段，请选择一个",
				Options: groupMatches,
			}},
		}
	}

	var valueMatches []string
	if valueRaw != "" {
		valueMatches, _ = matchedColumns(valueRaw, append(snapshot.Columns, numeric...))
		if len(valueMatches) == 0 && valueAnswer == "" {
			return invalidPlan(
				"column_not_found",
				fmt.Sprintf("汇总列“%s”不存在，已停止生成预览", valueRaw),
				"value_column",
			)
		}
	}
	if len(valueMatches) > 1 && valueAnswer == "" {
		if ambiguitySeparator.MatchString(valueRaw) {
			return PlanResult{
				Status: "needs_input",
				Questions: []Question{{
					Key:     "value_column",
					Label:   "需求中出现了多个汇总字段，请选择一个",
					Options: valueMatches,
				}},
			}
		}
		valueMatches = valueMatches[len(valueMatches)-1:]
	}

	groupBy := firstOrEmpty(groupMatches)
	valueColumn := firstOrEmpty(valueMatches)
	questions := make([]Question, 0, 2)
	if groupBy == "" {
		questions = append(questions, Question{
			Key:     "group_by",
			Label:   "请选择用于分组汇总的列",
			Options: append([]string(nil), snapshot.Columns...),
		})
	}
	if valueColumn == "" {
		if len(numeric) == 0 {
			return invalidPlan("no_numeric_column", "表格中没有可用于求和的数值列", "value_column")
		}
		questions = append(questions, Question{
			Key:     "value_column",
			Label:   "请选择需要求和的数值列",
			Options: numeric,
		})
	}
	if len(questions) > 0 {
		return PlanResult{Status: "needs_input", Questions: questions}
	}

	if columnIndex(numeric, valueColumn) < 0 {
		return invalidPlan(
			"not_numeric",
			fmt.Sprintf("列“%s”包含非数字内容，无法求和，已停止生成预览", valueColumn),
			"value_column",
		)
	}
	if groupBy == valueColumn {
		groupOptions := excludeColumn(snapshot.Columns, valueColumn)
		if len(groupOptions) == 0 {
			return invalidPlan("no_group_column", "没有可用于分组的其他列", "group_by")
		}
		return PlanResult{
			Status: "needs_input",
			Questions: []Question{{
				Key:     "group_by",
				Label:   "分组列与汇总列相同，请重新选择分组列",
				Options: groupOptions,
			}},
		}
	}

	addShare := sharePattern.MatchString(prompt)
	shareColumn := ""
	if addShare {
		shareColumn = uniqueColumnName("占比", append(snapshot.Columns, groupBy, valueColumn))
	}
	plan := &OperationPlan{
		Kind:          "group_sum_share",
		Title:         fmt.Sprintf("按%s汇总%s", groupBy, valueColumn),
		Summary:       fmt.Sprintf("按“%s”分组，对“%s”求和", groupBy, valueColumn),
		GroupBy:       groupBy,
		ValueColumn:   valueColumn,
		AddShare:      addShare,
		ShareColumn:   shareColumn,
		OutputColumns: []string{groupBy, valueColumn},
		Steps: []PlanStep{
			{Operation: "group", Label: fmt.Sprintf("按“%s”分组", groupBy), Column: groupBy},
			{Operation: "sum", Label: fmt.Sprintf("对“%s”求和", valueColumn), Column: valueColumn},
		},
	}
	if addShare {
		plan.Title += "并计算占比"
		plan.Summary += fmt.Sprintf("，再按“%s / 总计”生成“%s”列", valueColumn, shareColumn)
		plan.OutputColumns = append(plan.OutputColumns, shareColumn)
		plan.Steps = append(plan.Steps, PlanStep{
			Operation: "share",
			Label:     fmt.Sprintf("计算“%s”，输出百分比", shareColumn),
			Column:    shareColumn,
		})
	}

	result, err := AggregateSumShare(snapshot, groupBy, valueColumn, shareColumn)
	if err != nil {
		return invalidPlan("calculation_error", err.Error(), "")
	}
	preview := PreviewOf(result)
	return PlanResult{
		Status:      "ready",
		Plan:        plan,
		Preview:     &preview,
		PreviewRows: len(preview.Rows),
		TotalRows:   len(result.Rows),
	}
}

func extractGroupPhrase(prompt string) string {
	if match := groupPattern.FindStringSubmatch(prompt); len(match) == 2 {
		return cleanFieldPhrase(match[1])
	}
	return ""
}

func extractValuePhrase(prompt string) string {
	match := valuePattern.FindStringSubmatch(prompt)
	if len(match) != 2 {
		match = afterOfPattern.FindStringSubmatch(prompt)
	}
	if len(match) == 2 {
		return cleanFieldPhrase(match[1])
	}
	return ""
}

func cleanFieldPhrase(value string) string {
	value = strings.TrimSpace(value)
	value = strings.TrimPrefix(value, "各")
	value = strings.TrimPrefix(value, "每个")
	value = strings.TrimPrefix(value, "所有")
	value = strings.TrimSuffix(value, "的")
	return strings.TrimSpace(value)
}

func matchedColumns(phrase string, columns []string) ([]string, bool) {
	phrase = strings.TrimSpace(phrase)
	if phrase == "" {
		return nil, false
	}
	exact := columnIndex(columns, phrase)
	if exact >= 0 {
		return []string{phrase}, true
	}

	parts := ambiguitySeparator.Split(phrase, -1)
	if len(parts) > 1 {
		var matches []string
		allExact := true
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if columnIndex(columns, part) < 0 {
				allExact = false
				break
			}
			matches = append(matches, part)
		}
		if allExact {
			return uniqueStrings(matches), true
		}
	}

	type occurrence struct {
		column string
		start  int
	}
	var found []occurrence
	for _, column := range uniqueStrings(columns) {
		if column == "" {
			continue
		}
		if start := strings.Index(phrase, column); start >= 0 {
			found = append(found, occurrence{column: column, start: start})
		}
	}
	if len(found) == 0 {
		return nil, false
	}
	sort.SliceStable(found, func(i, j int) bool {
		if found[i].start == found[j].start {
			return utf8.RuneCountInString(found[i].column) > utf8.RuneCountInString(found[j].column)
		}
		return found[i].start < found[j].start
	})
	matches := make([]string, 0, len(found))
	for _, item := range found {
		matches = append(matches, item.column)
	}
	return uniqueStrings(matches), true
}

func invalidPlan(code, message, field string) PlanResult {
	return PlanResult{
		Status: "invalid",
		Errors: []PlanError{{Code: code, Message: message, Field: field}},
	}
}

func firstOrEmpty(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]bool, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		if !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	return out
}

func excludeColumn(columns []string, excluded string) []string {
	out := make([]string, 0, len(columns))
	for _, column := range columns {
		if column != excluded {
			out = append(out, column)
		}
	}
	return out
}

func uniqueColumnName(base string, columns []string) string {
	candidate := base
	for index := 2; columnIndex(columns, candidate) >= 0; index++ {
		candidate = fmt.Sprintf("%s %d", base, index)
	}
	return candidate
}

func randomID() string {
	buffer := make([]byte, 8)
	if _, err := rand.Read(buffer); err != nil {
		panic("生成 ID 失败: " + err.Error())
	}
	return hex.EncodeToString(buffer)
}

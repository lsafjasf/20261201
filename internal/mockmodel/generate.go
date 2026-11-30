// Package mockmodel 用本地规则模拟大模型，从工单对话历史生成交接说明。
// 不依赖任何外部服务或网络，确定性输出，便于演示与测试。
package mockmodel

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"handover/internal/store"
)

const maxItems = 5

var (
	riskKeywords = []string{
		"投诉", "风险", "赔偿", "不满", "曝光", "监管", "工信部", "12315",
		"律师", "法律", "仲裁", "逾期", "故障", "中断", "断网", "安全",
		"泄露", "损失", "违约", "紧急", "催促", "最后期限", "拒缴",
	}
	commitmentKeywords = []string{
		"承诺", "保证", "答应", "回电", "回复", "安排", "跟进", "退款",
		"补偿", "上门", "确认", "点前", "之前", "工作日内", "小时内",
	}
	actionKeywords = []string{
		"需要", "请", "跟进", "确认", "核实", "审批", "联系", "安排",
		"回电", "排查", "升级", "对接", "提供", "处理", "回访",
	}
	deadlinePatterns = []string{
		`今天\d{1,2}点(?:前)?`, `明天\d{1,2}点(?:前)?`,
		`\d{1,2}月\d{1,2}日(?:前)?`, `\d{1,2}点前`,
		`\d+\s*个工作日内`, `\d+\s*小时内`, `本周[一二三四五日天]?`,
	}
	splitRe = regexp.MustCompile(`[。！？；!?;\n\r]+`)
)

// Generate 根据工单与对话历史生成交接说明草稿。
func Generate(t *store.Ticket, reason string) store.HandoverDraft {
	customerSentences, agentSentences := collectSentences(t)
	allSentences := append(append([]string{}, customerSentences...), agentSentences...)

	draft := store.HandoverDraft{
		Summary:     buildSummary(t, reason, customerSentences),
		Risks:       pickSentences(customerSentences, riskKeywords, maxItems),
		Commitments: pickSentences(agentSentences, commitmentKeywords, maxItems),
		NextActions: buildNextActions(t, reason, agentSentences, allSentences),
	}
	if len(draft.Risks) == 0 {
		draft.Risks = []string{"对话中未识别到明确风险信号，建议接手后再次确认客户情绪与投诉倾向。"}
	}
	if len(draft.Commitments) == 0 {
		draft.Commitments = []string{"暂无已向客户作出的明确承诺，接手后请勿先于核实结果对客户表态。"}
	}
	return draft
}

func collectSentences(t *store.Ticket) (customer, agent []string) {
	for _, msg := range t.Messages {
		for _, sent := range splitSentences(msg.Content) {
			if msg.Role == "customer" {
				customer = append(customer, sent)
			} else {
				agent = append(agent, sent)
			}
		}
	}
	return customer, agent
}

func splitSentences(content string) []string {
	var out []string
	for _, part := range splitRe.Split(content, -1) {
		part = strings.TrimSpace(strings.Trim(part, " 　\t，,"))
		if runeLen(part) >= 4 {
			out = append(out, part)
		}
	}
	return out
}

func runeLen(s string) int { return len([]rune(s)) }

func pickSentences(sentences, keywords []string, limit int) []string {
	type hit struct {
		sentence string
		weight   int
		order    int
	}
	var hits []hit
	seen := map[string]bool{}
	for i, sent := range sentences {
		if seen[sent] {
			continue
		}
		weight := 0
		lower := strings.ToLower(sent)
		for _, kw := range keywords {
			if strings.Contains(lower, strings.ToLower(kw)) {
				weight++
			}
		}
		if weight == 0 {
			continue
		}
		seen[sent] = true
		hits = append(hits, hit{sent, weight, i})
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].weight != hits[j].weight {
			return hits[i].weight > hits[j].weight
		}
		return hits[i].order < hits[j].order
	})
	out := make([]string, 0, limit)
	for _, h := range hits {
		if len(out) >= limit {
			break
		}
		out = append(out, h.sentence)
	}
	return out
}

func buildSummary(t *store.Ticket, reason string, customerSentences []string) string {
	core := "对话中未提取到客户文字描述"
	if len(customerSentences) > 0 {
		core = customerSentences[0]
		if runeLen(core) > 60 {
			core = string([]rune(core)[:60]) + "…"
		}
	}
	return fmt.Sprintf(
		"工单《%s》（%s/%s）含 %d 条对话，升级原因：%s。客户核心诉求：%s。",
		t.Subject, t.Category, t.Priority, len(t.Messages),
		orText(reason, "未填写"), core,
	)
}

func buildNextActions(t *store.Ticket, reason string, agent, all []string) []string {
	actions := pickSentences(agent, actionKeywords, 3)
	if d := findDeadline(all); d != "" {
		actions = append(actions, fmt.Sprintf("在承诺时限（%s）内完成处理并向客户同步进展", d))
	}
	if reason != "" {
		actions = append(actions, fmt.Sprintf("围绕升级原因「%s」制定处理方案并闭环", reason))
	}
	actions = append(actions, "接手后第一时间联系客户，确认问题现状与期望解决时限")
	return dedup(actions)[:min(len(actions), maxItems)]
}

func findDeadline(sentences []string) string {
	for _, pattern := range deadlinePatterns {
		re := regexp.MustCompile(pattern)
		for _, sent := range sentences {
			if m := re.FindString(sent); m != "" {
				return m
			}
		}
	}
	return ""
}

func dedup(items []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if !seen[item] {
			seen[item] = true
			out = append(out, item)
		}
	}
	return out
}

func orText(s, fallback string) string {
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return s
}

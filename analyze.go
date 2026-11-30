package main

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// numberRe 提取文本中的数字事实(含小数、百分号、货币与常见单位)。
var numberRe = regexp.MustCompile(`[¥$€£]?\d+(?:[-,]\d+)*(?:\.\d+)?\s*(?:%|元|块|万|亿|折|天|日|月|年|次|人|件|条|GB|MB|kg|km)?`)

// commitmentWords 是承诺类关键词表,用于识别承诺边界。
var commitmentWords = []string{
	"保证", "承诺", "无条件", "全额退款", "退款", "免费", "100%", "百分百",
	"终身", "绝不", "确保", "包赔", "保底", "随时退", "无效退款", "假一赔",
}

// channelRules 定义各渠道的长度上限与称谓要求。
var channelRules = map[string]struct {
	MaxLen         int
	NeedSalutation bool
}{
	"email": {MaxLen: 2000, NeedSalutation: true},
	"phone": {MaxLen: 500, NeedSalutation: true},
	"sms":   {MaxLen: 140, NeedSalutation: false},
}

func extractNumbers(text string) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range numberRe.FindAllString(text, -1) {
		m = strings.TrimSpace(m)
		if m == "" || seen[m] {
			continue
		}
		seen[m] = true
		out = append(out, m)
	}
	return out
}

func extractCommitments(text string) []string {
	seen := map[string]bool{}
	var out []string
	for _, w := range commitmentWords {
		if strings.Contains(text, w) && !seen[w] {
			seen[w] = true
			out = append(out, w)
		}
	}
	return out
}

// diffFacts 比较父版本与新版本,返回新增承诺与遗漏事实。
// 承诺边界:新版本中出现的承诺词必须落在脚本允许的承诺边界内,否则标记为新增承诺。
// 事实保护:父版本与脚本事实表中的数字/事实值若在新版本缺失,标记为遗漏。
func diffFacts(sc *Script, parentText, newText string) (added []string, omitted []string) {
	allowed := map[string]bool{}
	for _, c := range sc.Commitments {
		allowed[c] = true
	}
	parentCommit := map[string]bool{}
	for _, c := range extractCommitments(parentText) {
		parentCommit[c] = true
	}
	for _, c := range extractCommitments(newText) {
		if !parentCommit[c] && !allowed[c] {
			added = append(added, c)
		}
	}

	newNums := map[string]bool{}
	for _, n := range extractNumbers(newText) {
		newNums[n] = true
	}
	newTextNorm := strings.ReplaceAll(newText, " ", "")
	missing := map[string]bool{}
	for _, n := range extractNumbers(parentText) {
		if !newNums[n] && !strings.Contains(newTextNorm, n) {
			missing["数字 "+n] = true
		}
	}
	for _, f := range sc.Facts {
		if f.Value == "" {
			continue
		}
		inParent := strings.Contains(parentText, f.Value)
		inNew := strings.Contains(newText, f.Value)
		if inParent && !inNew {
			missing[fmt.Sprintf("事实「%s」: %s", f.Label, f.Value)] = true
		}
	}
	for k := range missing {
		omitted = append(omitted, k)
	}
	return added, omitted
}

// checkChannel 按渠道规则校验长度、称谓与必含信息。
func checkChannel(sc *Script, text string) []ChannelCheck {
	rule := channelRules[sc.Channel]
	var checks []ChannelCheck

	n := utf8.RuneCountInString(text)
	checks = append(checks, ChannelCheck{
		Rule:   "长度",
		Pass:   n <= rule.MaxLen,
		Detail: fmt.Sprintf("%d/%d 字", n, rule.MaxLen),
	})

	if rule.NeedSalutation {
		has := sc.Salutation != "" && strings.Contains(text, sc.Salutation)
		detail := "包含称谓「" + sc.Salutation + "」"
		if !has {
			detail = "缺少称谓「" + sc.Salutation + "」"
		}
		checks = append(checks, ChannelCheck{Rule: "称谓", Pass: has, Detail: detail})
	}

	for _, info := range sc.RequiredInfo {
		has := strings.Contains(text, info)
		detail := "包含必含信息「" + info + "」"
		if !has {
			detail = "缺少必含信息「" + info + "」"
		}
		checks = append(checks, ChannelCheck{Rule: "必含信息", Pass: has, Detail: detail})
	}
	return checks
}

// lineDiff 做简单的行级对比,供版本比较视图使用(不修改任何版本)。
type diffLine struct {
	Kind string `json:"kind"` // same | add | del
	Text string `json:"text"`
}

func lineDiff(a, b string) []diffLine {
	la, lb := strings.Split(a, "\n"), strings.Split(b, "\n")
	m, n := len(la), len(lb)
	// LCS 动态规划
	dp := make([][]int, m+1)
	for i := range dp {
		dp[i] = make([]int, n+1)
	}
	for i := m - 1; i >= 0; i-- {
		for j := n - 1; j >= 0; j-- {
			if la[i] == lb[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}
	var out []diffLine
	i, j := 0, 0
	for i < m && j < n {
		if la[i] == lb[j] {
			out = append(out, diffLine{"same", la[i]})
			i++
			j++
		} else if dp[i+1][j] >= dp[i][j+1] {
			out = append(out, diffLine{"del", la[i]})
			i++
		} else {
			out = append(out, diffLine{"add", lb[j]})
			j++
		}
	}
	for ; i < m; i++ {
		out = append(out, diffLine{"del", la[i]})
	}
	for ; j < n; j++ {
		out = append(out, diffLine{"add", lb[j]})
	}
	return out
}

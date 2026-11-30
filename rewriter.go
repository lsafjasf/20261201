package main

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

var toneCatalog = []Tone{
	{ID: "professional", Name: "专业严谨", Short: "专业", Description: "正式、清楚，减少口语化表达，不改变事实判断。"},
	{ID: "warm", Name: "温和亲和", Short: "温和", Description: "增加照顾读者感受的措辞，同时保留原有边界与风险提示。"},
	{ID: "concise", Name: "简洁直接", Short: "简洁", Description: "删去口语填充和重复连接，优先保留信息骨架。"},
	{ID: "assertive", Name: "坚定明确", Short: "坚定", Description: "使用更明确的动作表达，但不夸大结论或改写事实。"},
}

type rewriteRule struct {
	from  string
	to    string
	label string
}

type toneProfile struct {
	rules          []rewriteRule
	crossConnector string
	summary        string
}

var toneProfiles = map[string]toneProfile{
	"professional": {
		summary: "使用正式、可追溯的书面表达，保留原有主语和事实边界。",
		rules: []rewriteRule{
			{"关于本次发布，简单说：", "关于本次发布，具体说明如下：", "正式开场"},
			{"简单说：", "具体说明如下：", "正式开场"},
			{"我们修好了", "我们已修复", "书面动词"},
			{"修好了", "已修复", "书面动词"},
			{"也顺手优化了", "并同步优化了", "正式衔接"},
			{"顺手优化", "同步优化", "书面动词"},
			{"可以直接用", "可直接使用", "正式表达"},
			{"一般不超过", "通常不超过", "审慎表达"},
			{"如果", "若", "正式连词"},
		},
		crossConnector: "同时，",
	},
	"warm": {
		summary: "加入体谅读者的措辞和温和衔接，不弱化否定、风险或承诺边界。",
		rules: []rewriteRule{
			{"关于本次发布，简单说：", "关于本次发布，向您同步：", "亲和开场"},
			{"简单说：", "向您同步：", "亲和开场"},
			{"我们修好了", "我们已妥善修复", "温和动词"},
			{"修好了", "已妥善修复", "温和动词"},
			{"也顺手优化了", "并同步优化了", "温和衔接"},
			{"可以直接用", "可放心直接使用", "安抚表达"},
		},
		crossConnector: "此外，",
	},
	"concise": {
		summary: "删去话语填充与重复主语，保留关键事实、数字和限定条件。",
		rules: []rewriteRule{
			{"关于本次发布，简单说：", "本次发布：", "压缩开场"},
			{"简单说：", "", "删去填充"},
			{"我们修好了", "已修复", "删去主语"},
			{"修好了", "已修复", "压缩动词"},
			{"也顺手优化了", "并优化了", "压缩衔接"},
			{"顺手优化了", "优化了", "删去修饰"},
			{"可以直接用", "可直接使用", "压缩表达"},
			{"一般", "", "删去模糊副词"},
			{"我们", "", "删去主语"},
			{"如果", "若", "压缩连词"},
		},
		crossConnector: "同时，",
	},
	"assertive": {
		summary: "使用更明确的动作与衔接，不改变事实等级、数字承诺和否定范围。",
		rules: []rewriteRule{
			{"关于本次发布，简单说：", "关于本次发布，明确说明：", "明确开场"},
			{"简单说：", "明确说明：", "明确开场"},
			{"我们修好了", "我们已彻底修复", "明确动词"},
			{"修好了", "已彻底修复", "明确动词"},
			{"也顺手优化了", "并全面优化了", "明确衔接"},
			{"可以直接用", "可直接使用", "明确表达"},
			{"一般不超过", "通常不超过", "审慎表达"},
			{"如果", "若", "明确连词"},
		},
		crossConnector: "此外，",
	},
}

func analyzeDocument(doc *Document, version *Version, toneID string) AnalyzeResponse {
	profile, ok := toneProfiles[toneID]
	if !ok {
		profile = toneProfiles["professional"]
		toneID = "professional"
	}

	response := AnalyzeResponse{
		BaseVersionID: version.ID,
		Tone:          toneID,
		Items:         make([]Suggestion, 0, len(version.Sentences)+1),
	}
	allProtected := make([]ProtectedItem, 0)

	for index, sentence := range version.Sentences {
		item := buildSentenceSuggestion(doc, sentence, index, len(version.Sentences), toneID, profile)
		response.Items = append(response.Items, item)
		allProtected = append(allProtected, item.Protected...)
	}

	if cross, ok := buildCrossSuggestion(doc, version, toneID, profile); ok {
		response.Items = append(response.Items, cross)
		allProtected = append(allProtected, cross.Protected...)
	}

	response.Protected = uniqueProtectionItems(allProtected)
	response.Counts = protectionCounts(response.Protected)
	return response
}

func buildSentenceSuggestion(doc *Document, sentence Sentence, index, total int, toneID string, profile toneProfile) Suggestion {
	originalReport := inspectProtection(sentence.Text, doc.Glossary)
	proposed, changes := applyToneRules(sentence.Text, profile.rules, doc.Glossary)

	if toneID == "warm" {
		if strings.Contains(proposed, "数据存储格式") && !strings.HasPrefix(proposed, "请您放心") {
			proposed = "请您放心，" + proposed
			changes = append(changes, Change{Label: "安抚表达", From: "（句首）", To: "请您放心，", Count: 1})
		}
		if index == total-1 && !strings.Contains(proposed, "感谢您的理解") {
			proposed = strings.TrimSpace(proposed) + "感谢您的理解与支持。"
			changes = append(changes, Change{Label: "感谢收束", From: "（句尾）", To: "感谢您的理解与支持。", Count: 1})
		}
	}

	proposed = sealSentence(sentence.Text, proposed)
	missing := missingGuards(sentence.Text, proposed, doc.Glossary)
	if len(missing) > 0 {
		proposed = sentence.Text
		changes = nil
	}

	changed := normalizeComparable(proposed) != normalizeComparable(sentence.Text)
	reason := suggestionReason(profile.summary, changes, originalReport, changed)
	if !changed {
		proposed = sentence.Text
	}

	return Suggestion{
		ID:                "s-" + sentence.ID,
		Kind:              "sentence",
		SentenceIDs:       []string{sentence.ID},
		OriginalSentences: []Sentence{sentence},
		ProposedSentences: []string{proposed},
		Reason:            reason,
		Changes:           changes,
		Protected:         originalReport.Items,
		Impact:            fmt.Sprintf("影响 1 句 · %s", sourceLabel(sentence.SourceRefs)),
		Changed:           changed,
	}
}

func buildCrossSuggestion(doc *Document, version *Version, toneID string, profile toneProfile) (Suggestion, bool) {
	if len(version.Sentences) < 2 {
		return Suggestion{}, false
	}

	base := version.Sentences[:2]
	proposals := make([]string, 0, 2)
	changes := make([]Change, 0)
	protected := make([]ProtectedItem, 0)

	for index, sentence := range base {
		report := inspectProtection(sentence.Text, doc.Glossary)
		protected = append(protected, report.Items...)
		proposed, sentenceChanges := applyToneRules(sentence.Text, profile.rules, doc.Glossary)
		proposed = sealSentence(sentence.Text, proposed)
		if index == 1 && !strings.HasPrefix(proposed, profile.crossConnector) {
			proposed = profile.crossConnector + proposed
			sentenceChanges = append(sentenceChanges, Change{
				Label: "跨句衔接", From: "（句首）", To: profile.crossConnector, Count: 1,
			})
		}
		proposals = append(proposals, proposed)
		changes = append(changes, sentenceChanges...)
	}

	originalText := sentenceText(base)
	proposedText := strings.Join(proposals, "")
	if len(missingGuards(originalText, proposedText, doc.Glossary)) > 0 {
		return Suggestion{}, false
	}
	if normalizeComparable(originalText) == normalizeComparable(proposedText) {
		return Suggestion{}, false
	}

	ids := []string{base[0].ID, base[1].ID}
	refs := []string{sourceLabel(base[0].SourceRefs), sourceLabel(base[1].SourceRefs)}
	reason := "跨句处理前两句的衔接与语气，使表达更连贯；两条原句分别保留引用，任何保护项缺失都会取消该建议。"
	if len(changes) == 0 {
		reason = "跨句建议未找到可安全替换的措辞，建议保留原句。"
	}

	return Suggestion{
		ID:                "x-" + strings.Join(ids, "-"),
		Kind:              "cross",
		SentenceIDs:       ids,
		OriginalSentences: append([]Sentence(nil), base...),
		ProposedSentences: proposals,
		Reason:            reason,
		Changes:           changes,
		Protected:         uniqueProtectionItems(protected),
		Impact:            fmt.Sprintf("影响 2 句 · %s、%s", refs[0], refs[1]),
		Changed:           true,
	}, true
}

func applyToneRules(text string, rules []rewriteRule, glossary []string) (string, []Change) {
	current := strings.TrimSpace(text)
	changes := make([]Change, 0)
	for _, rule := range rules {
		report := inspectProtection(current, glossary)
		spans := protectedSpans(current, report)
		next, count := replaceAllSafe(current, rule.from, rule.to, spans)
		if count == 0 {
			continue
		}
		next = tidyProposal(next)
		if next == "" {
			continue
		}
		current = next
		changes = append(changes, Change{Label: rule.label, From: rule.from, To: rule.to, Count: count})
	}
	return current, changes
}

func replaceAllSafe(text, from, to string, spans []byteSpan) (string, int) {
	if from == "" || !strings.Contains(text, from) {
		return text, 0
	}
	var builder strings.Builder
	offset := 0
	count := 0
	for offset < len(text) {
		index := strings.Index(text[offset:], from)
		if index < 0 {
			builder.WriteString(text[offset:])
			break
		}
		start := offset + index
		end := start + len(from)
		builder.WriteString(text[offset:start])
		if overlapsProtected(start, end, spans) {
			builder.WriteString(text[start:end])
		} else {
			builder.WriteString(to)
			count++
		}
		offset = end
	}
	if offset == len(text) && builder.Len() == 0 {
		return text, 0
	}
	return builder.String(), count
}

func tidyProposal(text string) string {
	text = strings.TrimSpace(text)
	for strings.Contains(text, "，，") {
		text = strings.ReplaceAll(text, "，，", "，")
	}
	text = strings.ReplaceAll(text, "：，", "：")
	text = strings.ReplaceAll(text, "。，", "。")
	text = strings.TrimLeft(text, "，,；;：: ")
	return text
}

func sealSentence(original, proposed string) string {
	proposed = tidyProposal(proposed)
	if proposed == "" {
		return original
	}
	if len(original) == 0 {
		return proposed
	}
	last, _ := utf8LastRune(original)
	if strings.ContainsRune("。！？!?", last) {
		candidate, _ := utf8LastRune(proposed)
		if !strings.ContainsRune("。！？!?", candidate) {
			proposed += string(last)
		}
	}
	return proposed
}

func sentenceText(sentences []Sentence) string {
	var builder strings.Builder
	for _, sentence := range sentences {
		builder.WriteString(sentence.Text)
	}
	return builder.String()
}

func normalizeComparable(text string) string {
	return strings.TrimSpace(strings.ReplaceAll(text, " ", ""))
}

func sourceLabel(refs []string) string {
	if len(refs) == 0 {
		return "原句"
	}
	return strings.Join(refs, "、")
}

func suggestionReason(summary string, changes []Change, report protectionReport, changed bool) string {
	protectedTotal := len(report.Items)
	if !changed {
		if protectedTotal > 0 {
			return fmt.Sprintf("%s 该句含 %d 个受保护片段，当前未找到可安全替换的措辞，建议保留原句。", summary, protectedTotal)
		}
		return summary + " 当前表达已基本符合该语气，建议保留原句。"
	}

	parts := make([]string, 0, len(changes))
	for _, change := range changes {
		to := change.To
		if to == "" {
			to = "删除"
		}
		parts = append(parts, fmt.Sprintf("%s → %s", change.From, to))
	}
	return summary + " 调整：" + strings.Join(parts, "；") + "。"
}

func utf8LastRune(text string) (rune, int) {
	r, size := utf8.DecodeLastRuneInString(text)
	return r, size
}

package contentreview

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

type ruleHit struct {
	TargetKey    string
	Scope        string
	AttachmentID string
	Message      string
	Detail       string
}

var urlPattern = regexp.MustCompile(`(?:https?://|www\.)[^\s，。；;]+`)

func evaluateRule(article *Article, rule Rule, model *MockModel) []ruleHit {
	switch rule.Check.Kind {
	case "title_chars":
		return checkChars(strings.TrimSpace(article.Title), rule, "标题", "title")
	case "body_chars":
		return checkChars(strings.TrimSpace(article.Body), rule, "正文", "body")
	case "title_terms":
		return checkTerms(article.Title, rule.Check.Terms, "标题", "title")
	case "body_terms":
		return checkTerms(article.Body, rule.Check.Terms, "正文", "body")
	case "text_terms":
		return checkTerms(article.Title+"\n"+article.Body, rule.Check.Terms, "标题或正文", "title_body")
	case "title_requires_any":
		if !containsAny(article.Title, rule.Check.Terms) {
			return []ruleHit{{
				TargetKey: "title",
				Scope:     "title",
				Message:   "标题没有包含规则要求的关键信息",
				Detail:    "建议包含以下任意表达之一：" + strings.Join(rule.Check.Terms, "、"),
			}}
		}
	case "body_requires_any":
		if !containsAny(article.Body, rule.Check.Terms) {
			return []ruleHit{{
				TargetKey: "body",
				Scope:     "body",
				Message:   "正文缺少规则要求的信息",
				Detail:    "需要包含以下任意表达之一：" + strings.Join(rule.Check.Terms, "、"),
			}}
		}
	case "title_has_prefix":
		title := strings.TrimSpace(article.Title)
		for _, prefix := range rule.Check.Terms {
			if strings.HasPrefix(title, prefix) {
				return []ruleHit{{
					TargetKey: "title",
					Scope:     "title",
					Message:   fmt.Sprintf("标题以 %q 前缀开头", prefix),
					Detail:    "建议将地点或栏目前缀移到正文，把最重要的信息放在标题开头。",
				}}
			}
		}
	case "body_links_https":
		var unsafe []string
		for _, link := range urlPattern.FindAllString(article.Body, -1) {
			lower := strings.ToLower(link)
			if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "www.") {
				unsafe = append(unsafe, link)
			}
		}
		if len(unsafe) > 0 {
			sort.Strings(unsafe)
			return []ruleHit{{
				TargetKey: "body",
				Scope:     "body",
				Message:   fmt.Sprintf("发现 %d 个非 HTTPS 链接", len(unsafe)),
				Detail:    "请替换为 HTTPS 或移除链接：" + strings.Join(unsafe, "、"),
			}}
		}
	case "attachment_count":
		count := len(article.Attachments)
		if rule.Check.Min > 0 && count < rule.Check.Min {
			return []ruleHit{{
				TargetKey: "attachments",
				Scope:     "article",
				Message:   fmt.Sprintf("附件数量为 %d，少于要求的 %d", count, rule.Check.Min),
				Detail:    "请补充配套附件后重新检查。",
			}}
		}
		if rule.Check.Max > 0 && count > rule.Check.Max {
			return []ruleHit{{
				TargetKey: "attachments",
				Scope:     "article",
				Message:   fmt.Sprintf("附件数量为 %d，超过上限 %d", count, rule.Check.Max),
				Detail:    "请精简附件，保留发布所需材料。",
			}}
		}
	case "attachment_extensions":
		var hits []ruleHit
		for _, attachment := range article.Attachments {
			extension := attachmentExtension(attachment)
			if extensionAllowed(extension, rule.Check.Extensions) {
				continue
			}
			hits = append(hits, ruleHit{
				TargetKey:    "attachment:" + attachment.ID,
				Scope:        "attachment",
				AttachmentID: attachment.ID,
				Message:      fmt.Sprintf("附件“%s”的格式 %s 不受推荐", attachment.Name, extension),
				Detail:       "建议转换为以下格式之一：" + strings.Join(rule.Check.Extensions, "、"),
			})
		}
		return hits
	case "attachment_size":
		var hits []ruleHit
		for _, attachment := range article.Attachments {
			if rule.Check.Max > 0 && attachment.SizeKB > int64(rule.Check.Max) {
				hits = append(hits, ruleHit{
					TargetKey:    "attachment:" + attachment.ID,
					Scope:        "attachment",
					AttachmentID: attachment.ID,
					Message:      fmt.Sprintf("附件“%s”体积为 %d KB，超过上限", attachment.Name, attachment.SizeKB),
					Detail:       fmt.Sprintf("请压缩至 %d KB 以内。", rule.Check.Max),
				})
			}
		}
		return hits
	case "model_signal":
		value, label, matched := modelSignalValue(model.Analyze(article.Title, article.Body), rule.Check.Signal)
		triggered := value > rule.Check.Threshold
		if rule.Check.Direction == "below" {
			triggered = value < rule.Check.Threshold
		}
		if !triggered {
			return nil
		}
		detail := fmt.Sprintf("本地模型测得“%s”为 %s，规则阈值 %s。", label, formatNumber(value), formatNumber(rule.Check.Threshold))
		if matched != "" {
			detail += "命中表达：" + matched
		}
		return []ruleHit{{
			TargetKey: rule.Scope,
			Scope:     rule.Scope,
			Message:   fmt.Sprintf("%s信号不符合规则要求", label),
			Detail:    detail,
		}}
	default:
		return nil
	}
	return nil
}

func checkChars(value string, rule Rule, label, targetKey string) []ruleHit {
	length := utf8.RuneCountInString(value)
	switch {
	case rule.Check.Min > 0 && length < rule.Check.Min:
		return []ruleHit{{
			TargetKey: targetKey,
			Scope:     targetKey,
			Message:   fmt.Sprintf("%s长度为 %d 个字符，少于要求的 %d", label, length, rule.Check.Min),
			Detail:    fmt.Sprintf("请补充内容，至少达到 %d 个字符。", rule.Check.Min),
		}}
	case rule.Check.Max > 0 && length > rule.Check.Max:
		return []ruleHit{{
			TargetKey: targetKey,
			Scope:     targetKey,
			Message:   fmt.Sprintf("%s长度为 %d 个字符，超过上限 %d", label, length, rule.Check.Max),
			Detail:    fmt.Sprintf("请精简至 %d 个字符以内。", rule.Check.Max),
		}}
	}
	return nil
}

func checkTerms(value string, terms []string, label, targetKey string) []ruleHit {
	var matched []string
	for _, term := range terms {
		if strings.Contains(value, term) {
			matched = append(matched, term)
		}
	}
	if len(matched) == 0 {
		return nil
	}
	sort.Strings(matched)
	return []ruleHit{{
		TargetKey: targetKey,
		Scope:     targetKey,
		Message:   fmt.Sprintf("%s命中 %d 个需调整的表达", label, len(matched)),
		Detail:    "请检查并用更准确、可证实的表述替换：" + strings.Join(matched, "、"),
	}}
}

func containsAny(value string, terms []string) bool {
	for _, term := range terms {
		if strings.Contains(value, term) {
			return true
		}
	}
	return false
}

func attachmentExtension(attachment Attachment) string {
	extension := strings.ToLower(strings.TrimPrefix(attachment.Extension, "."))
	if extension == "" {
		extension = strings.TrimPrefix(strings.ToLower(filepath.Ext(attachment.Name)), ".")
	}
	if extension == "" {
		return "未知"
	}
	return extension
}

func extensionAllowed(extension string, allowed []string) bool {
	for _, candidate := range allowed {
		if strings.EqualFold(strings.TrimPrefix(candidate, "."), extension) {
			return true
		}
	}
	return false
}

func modelSignalValue(signals ModelSignals, name string) (float64, string, string) {
	switch name {
	case "clickbait":
		return float64(signals.Clickbait), "标题党词", strings.Join(signals.Matched["clickbait"], "、")
	case "casualTone":
		return float64(signals.CasualTone), "口语化程度", strings.Join(signals.Matched["casualTone"], "、")
	case "promotion":
		return float64(signals.Promotion), "推广词数量", strings.Join(signals.Matched["promotion"], "、")
	case "vividAction":
		return float64(signals.VividAction), "画面感动词", strings.Join(signals.Matched["vividAction"], "、")
	case "digitCount":
		return float64(signals.DigitCount), "数字信息", ""
	case "readableScore":
		return float64(signals.ReadableScore), "可读性评分", ""
	default:
		return 0, name, ""
	}
}

func formatNumber(value float64) string {
	if value == float64(int64(value)) {
		return fmt.Sprintf("%d", int64(value))
	}
	return fmt.Sprintf("%.1f", value)
}

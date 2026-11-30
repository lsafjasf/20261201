package copycheck

import (
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"

	"socialcopy/internal/domain"
)

var (
	linkPattern  = regexp.MustCompile(`(?i)https?://[a-z0-9._~:/?#\[\]@!$&'()*+,;=%-]+`)
	spacePattern = regexp.MustCompile(`\s+`)
)

func CheckVariant(content string, rule domain.ChannelRule) domain.CheckResult {
	now := time.Now().UTC()
	length := len([]rune(content))
	links := ExtractLinks(content)
	result := domain.CheckResult{
		Length:    length,
		Limit:     rule.MaxLength,
		LinkCount: len(links),
		Issues:    []domain.Issue{},
		CheckedAt: now,
	}
	add := func(code, message string) {
		result.Issues = append(result.Issues, domain.Issue{
			Code: code, Message: message, Severity: "error",
		})
	}

	if strings.TrimSpace(content) == "" {
		add("empty", "文案不能为空。")
	}
	if length > rule.MaxLength {
		add("length", fmt.Sprintf("当前 %d 字符，超出 %s 上限 %d 字符。", length, rule.Name, rule.MaxLength))
	}
	switch rule.LinkPolicy {
	case domain.LinkRequired:
		if len(links) == 0 {
			add("link_required", fmt.Sprintf("%s文案必须包含 1 个链接。", rule.Name))
		}
	case domain.LinkForbidden:
		if len(links) > 0 {
			add("link_forbidden", fmt.Sprintf("%s文案不允许出现外链。", rule.Name))
		}
	}
	if rule.LinkPolicy != domain.LinkForbidden && len(links) > rule.MaxLinks {
		add("link_count", fmt.Sprintf("检测到 %d 个链接，%s最多允许 %d 个。", len(links), rule.Name, rule.MaxLinks))
	}
	for _, phrase := range rule.ForbiddenPhrases {
		if phrase != "" && strings.Contains(content, phrase) {
			add("forbidden_phrase", fmt.Sprintf("含%s禁用表述“%s”。", rule.Name, phrase))
		}
	}
	result.Valid = len(result.Issues) == 0
	return result
}

func ExtractLinks(content string) []string {
	matches := linkPattern.FindAllString(content, -1)
	links := make([]string, 0, len(matches))
	for _, match := range matches {
		match = strings.TrimRight(match, ".,;:!?，。；：！？、）)]}")
		if match != "" {
			links = append(links, match)
		}
	}
	return links
}

func ReviewAngles(variants []domain.Variant) domain.AngleReview {
	now := time.Now().UTC()
	review := domain.AngleReview{
		Valid:     true,
		Details:   []string{},
		CheckedAt: now,
	}
	if len(variants) != 3 {
		review.Valid = false
		review.Details = append(review.Details, fmt.Sprintf("当前有 %d 条变体，必须恰好 3 条。", len(variants)))
	}

	channels := map[string]bool{}
	angles := map[string]bool{}
	claims := map[string]bool{}
	for _, variant := range variants {
		if channels[variant.Channel] {
			review.Valid = false
			review.Details = append(review.Details, "同一渠道出现了重复变体。")
		}
		channels[variant.Channel] = true
		if angles[variant.Angle.ID] {
			review.Valid = false
			review.Details = append(review.Details, fmt.Sprintf("角度“%s”与其他变体重复。", variant.Angle.Label))
		}
		angles[variant.Angle.ID] = true
		if claims[variant.Angle.ClaimID] {
			review.Valid = false
			review.Details = append(review.Details, fmt.Sprintf("主张“%s”与其他变体重复。", variant.Angle.Claim))
		}
		claims[variant.Angle.ClaimID] = true
	}

	for i := 0; i < len(variants); i++ {
		for j := i + 1; j < len(variants); j++ {
			score := Similarity(variants[i].Content, variants[j].Content)
			if score >= 0.82 {
				review.Valid = false
				review.Details = append(review.Details, fmt.Sprintf(
					"%s与%s表述过于接近（相似度 %.0f%%），请换一个切入角度。",
					variants[i].ChannelName, variants[j].ChannelName, score*100,
				))
			}
		}
	}

	if review.Valid {
		labels := make([]string, 0, len(variants))
		for _, variant := range variants {
			labels = append(labels, variant.Angle.Label)
		}
		review.Summary = "3 条变体角度与核心主张均不重复：" + strings.Join(labels, " / ")
	} else {
		review.Summary = fmt.Sprintf("发现 %d 项跨变体问题，需要调整。", len(review.Details))
	}
	return review
}

func Similarity(left, right string) float64 {
	a := ngrams(normalize(left), 2)
	b := ngrams(normalize(right), 2)
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	intersection := 0
	for token := range a {
		if b[token] {
			intersection++
		}
	}
	union := len(a) + len(b) - intersection
	return float64(intersection) / float64(union)
}

func normalize(value string) string {
	value = linkPattern.ReplaceAllString(value, "")
	value = spacePattern.ReplaceAllString(value, "")
	var builder strings.Builder
	for _, r := range value {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			builder.WriteRune(r)
		}
	}
	return strings.ToLower(builder.String())
}

func ngrams(value string, size int) map[string]bool {
	runes := []rune(value)
	result := map[string]bool{}
	if len(runes) < size {
		if len(runes) > 0 {
			result[string(runes)] = true
		}
		return result
	}
	for i := 0; i+size <= len(runes); i++ {
		result[string(runes[i:i+size])] = true
	}
	return result
}

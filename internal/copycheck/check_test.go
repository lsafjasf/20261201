package copycheck

import (
	"strings"
	"testing"
	"time"

	"socialcopy/internal/domain"
)

func TestCheckVariant(t *testing.T) {
	base := domain.ChannelRule{
		Channel:          "weibo",
		Name:             "微博",
		MaxLength:        40,
		LinkPolicy:       domain.LinkRequired,
		MaxLinks:         1,
		ForbiddenPhrases: []string{"绝对", "100%"},
	}
	tests := []struct {
		name      string
		content   string
		rule      domain.ChannelRule
		wantValid bool
		wantIssue string
	}{
		{
			name:      "valid required link",
			content:   "轻量通勤 https://x.co",
			rule:      base,
			wantValid: true,
		},
		{
			name:      "too long",
			content:   strings.Repeat("超", 41),
			rule:      base,
			wantIssue: "超出",
		},
		{
			name:      "missing required link",
			content:   "轻量通勤",
			rule:      base,
			wantIssue: "必须包含 1 个链接",
		},
		{
			name:    "forbidden link",
			content: "轻量通勤 https://example.com/a",
			rule: domain.ChannelRule{
				Name: "小红书", MaxLength: 100, LinkPolicy: domain.LinkForbidden,
			},
			wantIssue: "不允许出现外链",
		},
		{
			name:      "forbidden phrase",
			content:   "绝对好用的杯子 https://example.com/a",
			rule:      base,
			wantIssue: "禁用表述",
		},
		{
			name:      "too many links",
			content:   "看这里 https://a.example https://b.example",
			rule:      base,
			wantIssue: "最多允许 1 个",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result := CheckVariant(test.content, test.rule)
			if result.Valid != test.wantValid {
				t.Fatalf("valid = %v, want %v; issues=%+v", result.Valid, test.wantValid, result.Issues)
			}
			if test.wantIssue != "" {
				var messages []string
				for _, issue := range result.Issues {
					messages = append(messages, issue.Message)
				}
				if !strings.Contains(strings.Join(messages, " "), test.wantIssue) {
					t.Fatalf("issues %q do not contain %q", messages, test.wantIssue)
				}
			}
		})
	}
}

func TestExtractLinksTrimsPunctuation(t *testing.T) {
	links := ExtractLinks("详情：https://example.com/a。备用 https://example.com/b）")
	if len(links) != 2 {
		t.Fatalf("got %d links: %#v", len(links), links)
	}
	if links[0] != "https://example.com/a" || links[1] != "https://example.com/b" {
		t.Fatalf("unexpected links: %#v", links)
	}
}

func TestReviewAngles(t *testing.T) {
	now := time.Now()
	variants := []domain.Variant{
		{Channel: "xiaohongshu", ChannelName: "小红书", Content: "早八赶车时，轻装出门的随身补水方案。", Angle: domain.Angle{ID: "scene", Label: "通勤场景", ClaimID: "portable"}},
		{Channel: "weibo", ChannelName: "微博", Content: "容量 360ml，重量 210g，参数逐项核验。", Angle: domain.Angle{ID: "evidence", Label: "参数核验", ClaimID: "spec"}},
		{Channel: "wechat", ChannelName: "微信", Content: "担心清洗和密封，可以先看结构说明。", Angle: domain.Angle{ID: "objection", Label: "顾虑回应", ClaimID: "care"}},
	}
	review := ReviewAngles(variants)
	if !review.Valid {
		t.Fatalf("expected valid review, got %+v", review)
	}
	if !review.CheckedAt.After(now.Add(-time.Second)) {
		t.Fatalf("review timestamp was not set")
	}

	variants[2].Angle = variants[1].Angle
	review = ReviewAngles(variants)
	if review.Valid {
		t.Fatal("duplicate angle should be invalid")
	}
	if !strings.Contains(strings.Join(review.Details, " "), "重复") {
		t.Fatalf("expected duplicate detail, got %+v", review.Details)
	}
}

func TestReviewAnglesRejectsNearDuplicateCopy(t *testing.T) {
	variants := []domain.Variant{
		{Channel: "xiaohongshu", ChannelName: "小红书", Content: "早八通勤带上轻量随行杯，随时补水。", Angle: domain.Angle{ID: "a", Label: "A", ClaimID: "a"}},
		{Channel: "weibo", ChannelName: "微博", Content: "早八通勤带上轻量随行杯，随时补水。", Angle: domain.Angle{ID: "b", Label: "B", ClaimID: "b"}},
		{Channel: "wechat", ChannelName: "微信", Content: "清洁与密封结构说明。", Angle: domain.Angle{ID: "c", Label: "C", ClaimID: "c"}},
	}
	review := ReviewAngles(variants)
	if review.Valid {
		t.Fatal("near duplicate content should be invalid")
	}
}

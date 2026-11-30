package suggest

import (
	"strings"
	"testing"
	"time"
)

const testBody = "王磊、陈晨，你们好：\n\nQ4 市场预算方案我已经更新，重点调整了内容投放和线下活动的比例。请在本周五前确认各渠道额度。\n\n附件是预算明细。\n\n谢谢！"

func testInput() Input {
	return Input{
		Body: testBody,
		To: []Recipient{
			{Name: "王磊", Email: "wanglei@example.com"},
			{Name: "陈晨", Email: "chenchen@example.com"},
		},
	}
}

func testHistory() []HistoryItem {
	now := time.Date(2026, 11, 28, 8, 0, 0, 0, time.UTC)
	return []HistoryItem{
		{
			ID: "h-1", Subject: "Re: Q4 市场预算方案确认", To: testInput().To,
			BodyExcerpt: "确认预算方案", CreatedAt: now, AdoptedCount: 3,
		},
		{
			ID: "h-2", Subject: "Q4 市场预算方案确认 - 李娜",
			To:          []Recipient{{Name: "李娜", Email: "lina@example.com"}},
			BodyExcerpt: "与李娜确认预算", CreatedAt: now.Add(-time.Hour),
		},
		{
			ID: "h-3", Subject: "王磊：Q4 市场预算方案确认", To: testInput().To,
			BodyExcerpt: "只称呼王磊", CreatedAt: now.Add(-2 * time.Hour),
		},
	}
}

func TestGenerateMergesDuplicatesBeforeRanking(t *testing.T) {
	result := Generate(testInput(), testHistory())
	if len(result.Candidates) == 0 {
		t.Fatal("expected candidates")
	}

	var merged *Candidate
	for i := range result.Candidates {
		if result.Candidates[i].Subject == "Q4 市场预算方案确认" {
			merged = &result.Candidates[i]
			break
		}
	}
	if merged == nil {
		t.Fatalf("expected merged subject, got %#v", result.Candidates)
	}
	if merged.MergedCount != 2 {
		t.Fatalf("expected 2 merged occurrences, got %d", merged.MergedCount)
	}
	if !contains(merged.Sources, "body") || !contains(merged.Sources, "history") {
		t.Fatalf("expected body and history sources, got %v", merged.Sources)
	}

	for i := 1; i < len(result.Candidates); i++ {
		previous := result.Candidates[i-1]
		current := result.Candidates[i]
		if previous.Completeness < current.Completeness {
			t.Fatalf("completeness order broken at %d: %d < %d", i, previous.Completeness, current.Completeness)
		}
		if previous.Completeness == current.Completeness && previous.LengthScore < current.LengthScore {
			t.Fatalf("length order broken at %d: %d < %d", i, previous.LengthScore, current.LengthScore)
		}
	}
}

func TestGenerateFiltersRecipientConflicts(t *testing.T) {
	result := Generate(testInput(), testHistory())
	if len(result.Filtered) < 2 {
		t.Fatalf("expected recipient conflicts, got %#v", result.Filtered)
	}
	for _, candidate := range result.Candidates {
		if strings.Contains(candidate.Subject, "李娜") {
			t.Fatalf("candidate with non-current recipient was not filtered: %s", candidate.Subject)
		}
		if strings.HasPrefix(candidate.Subject, "王磊：") {
			t.Fatalf("candidate addressing only part of recipients was not filtered: %s", candidate.Subject)
		}
	}
	for _, item := range result.Filtered {
		if !strings.Contains(item.Reason, "收件人") {
			t.Fatalf("expected recipient reason, got %q", item.Reason)
		}
	}
}

func TestGenerateDerivesTopicFromBodyInsteadOfGreeting(t *testing.T) {
	result := Generate(testInput(), nil)
	if len(result.Candidates) == 0 {
		t.Fatal("expected candidates")
	}
	if result.Context.Deadline != "本周五" {
		t.Fatalf("expected deadline 本周五, got %q", result.Context.Deadline)
	}
	if result.Context.Action != "确认" {
		t.Fatalf("expected action 确认, got %q", result.Context.Action)
	}
	for _, candidate := range result.Candidates {
		if strings.Contains(candidate.Subject, "你们好") {
			t.Fatalf("greeting leaked into subject: %s", candidate.Subject)
		}
	}
	if !strings.Contains(result.Candidates[0].Subject, "预算") {
		t.Fatalf("expected budget topic at top, got %s", result.Candidates[0].Subject)
	}
}

func TestCompareFindsSharedAndUniqueKeywords(t *testing.T) {
	items := testHistory()[:1]
	items = append(items,
		HistoryItem{ID: "h-4", Subject: "Q4 市场预算方案｜本周五前反馈", To: testInput().To},
		HistoryItem{ID: "h-5", Subject: "关于Q4预算调整与渠道分配的说明", To: testInput().To},
	)
	result := Compare(items)
	if len(result.Shared) != 2 || !contains(result.Shared, "Q4") || !contains(result.Shared, "预算") {
		t.Fatalf("unexpected shared keywords: %v", result.Shared)
	}
	if len(result.Items) != 3 {
		t.Fatalf("expected 3 comparison items, got %d", len(result.Items))
	}
	if !contains(result.Items[1].UniqueKeywords, "反馈") {
		t.Fatalf("expected unique keyword 反馈, got %v", result.Items[1].UniqueKeywords)
	}
}

func contains(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}

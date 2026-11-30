package contentreview

import (
	"path/filepath"
	"testing"
	"time"
)

func testCatalog(t *testing.T) *Catalog {
	t.Helper()
	catalog, err := LoadCatalog(filepath.Join("..", "..", "data", "rules.json"))
	if err != nil {
		t.Fatalf("LoadCatalog() error = %v", err)
	}
	return catalog
}

func TestCatalogSelectsVersionByArticleType(t *testing.T) {
	catalog := testCatalog(t)
	tests := []struct {
		articleType string
		wantID      string
		wantVersion int
	}{
		{articleType: "news", wantID: "news-rules-v2", wantVersion: 2},
		{articleType: "tutorial", wantID: "tutorial-rules-v3", wantVersion: 3},
		{articleType: "marketing", wantID: "marketing-rules-v4", wantVersion: 4},
	}
	for _, test := range tests {
		t.Run(test.articleType, func(t *testing.T) {
			version, err := catalog.ActiveVersion(test.articleType)
			if err != nil {
				t.Fatalf("ActiveVersion() error = %v", err)
			}
			if version.ID != test.wantID || version.Version != test.wantVersion {
				t.Fatalf("got %s v%d, want %s v%d", version.ID, version.Version, test.wantID, test.wantVersion)
			}
		})
	}
}

func TestReviewRanksConflictByPriority(t *testing.T) {
	catalog := testCatalog(t)
	reviewer := NewReviewer(catalog)
	fixed := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	reviewer.SetClock(func() time.Time { return fixed })
	article := Article{
		ID:    "art-test-conflict",
		Title: "【上海】数据迁移实战：三天上手",
		Type:  "tutorial",
		Body:  "这是一段没有步骤说明的教程正文。",
	}
	version, _ := catalog.ActiveVersion("tutorial")
	run := reviewer.Review(&article, version, nil, "initial")
	if len(article.Conflicts) != 1 {
		t.Fatalf("conflicts = %d, want 1: %#v", len(article.Conflicts), article.Conflicts)
	}
	conflict := article.Conflicts[0]
	if conflict.WinnerRuleID != "tutorial-v3-title-benefit" {
		t.Fatalf("winner = %s, want tutorial-v3-title-benefit", conflict.WinnerRuleID)
	}
	if conflict.WinnerPriority != 90 {
		t.Fatalf("winner priority = %d, want 90", conflict.WinnerPriority)
	}
	for _, finding := range article.Findings {
		if finding.RuleID == conflict.WinnerRuleID && !finding.ConflictWinner {
			t.Fatal("winner finding was not marked")
		}
		if finding.RuleID == "tutorial-v3-title-place" && finding.ConflictWinner {
			t.Fatal("lower-priority finding was marked as winner")
		}
	}
	if run.Stats.Conflicts != 1 {
		t.Fatalf("run conflicts = %d, want 1", run.Stats.Conflicts)
	}
}

func TestPartialReviewOnlyReevaluatesChangedChannel(t *testing.T) {
	catalog := testCatalog(t)
	reviewer := NewReviewer(catalog)
	var clock time.Time
	reviewer.SetClock(func() time.Time { return clock })
	article := Article{
		ID:    "art-test-partial",
		Title: "重磅发布：储能行业迎来新方案",
		Type:  "news",
		Body:  "来源：记者现场报道。正文包含一个链接：http://example.com/test。",
		Attachments: []Attachment{
			{ID: "att-test", Name: "方案.pptx", Extension: "pptx"},
		},
	}
	version, _ := catalog.ActiveVersion("news")
	clock = time.Date(2026, 12, 1, 1, 0, 0, 0, time.UTC)
	reviewer.Review(&article, version, nil, "initial")
	attachmentBefore := mustFinding(t, article.Findings, "news-v2-attachment-type")

	clock = clock.Add(time.Minute)
	article.Title = "储能行业发布新一代储能方案"
	run := reviewer.Review(&article, version, []Channel{ChannelContent}, "content_update")
	for _, ruleID := range run.EvaluatedRuleIDs {
		if ruleID == "news-v2-attachment-type" {
			t.Fatal("attachment rule ran during a content-only review")
		}
	}
	attachmentAfter := mustFinding(t, article.Findings, "news-v2-attachment-type")
	if attachmentAfter.Status != FindingOpen {
		t.Fatalf("attachment status = %s, want open", attachmentAfter.Status)
	}
	if !attachmentAfter.LastSeenAt.Equal(attachmentBefore.LastSeenAt) {
		t.Fatal("unaffected attachment finding was re-evaluated")
	}
	if run.Preserved != 1 {
		t.Fatalf("preserved = %d, want 1", run.Preserved)
	}

	clickbait := mustFinding(t, article.Findings, "news-v2-title-clickbait")
	if clickbait.Status != FindingResolved {
		t.Fatalf("clickbait status = %s, want resolved", clickbait.Status)
	}
	clock = clock.Add(time.Minute)
	rerun := reviewer.Review(&article, version, []Channel{ChannelContent}, "content_update")
	clickbait = mustFinding(t, article.Findings, "news-v2-title-clickbait")
	if clickbait.Status != FindingResolved {
		t.Fatalf("resolved finding lost on rerun: %s", clickbait.Status)
	}
	if rerun.Stats.Resolved == 0 {
		t.Fatal("resolved count was cleared after rerun")
	}
	if rerun.ResolvedNow != 0 {
		t.Fatalf("resolvedNow = %d, want 0 for an already resolved item", rerun.ResolvedNow)
	}
}

func mustFinding(t *testing.T, findings []Finding, ruleID string) Finding {
	t.Helper()
	for _, finding := range findings {
		if finding.RuleID == ruleID {
			return finding
		}
	}
	t.Fatalf("finding for rule %s not found", ruleID)
	return Finding{}
}

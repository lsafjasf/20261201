package contentreview

import (
	"errors"
	"path/filepath"
	"testing"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	service, err := OpenService(
		filepath.Join("..", "..", "data", "rules.json"),
		filepath.Join(t.TempDir(), "state.json"),
		filepath.Join("..", "..", "data", "articles.json"),
	)
	if err != nil {
		t.Fatalf("OpenService() error = %v", err)
	}
	return service
}

func TestIgnoreRequiresReasonAndPersistsAudit(t *testing.T) {
	service := newTestService(t)
	detail, err := service.GetArticle("art-tutorial-migration")
	if err != nil {
		t.Fatalf("GetArticle() error = %v", err)
	}
	blockingBefore := detail.Stats.BlockingOpen
	var target Finding
	for _, finding := range detail.Article.Findings {
		if finding.Severity == SeverityBlocking && finding.Status == FindingOpen {
			target = finding
			break
		}
	}
	if target.ID == "" {
		t.Fatal("no blocking finding to ignore")
	}

	_, err = service.IgnoreFinding(detail.Article.ID, target.ID, "  ", "编辑")
	var serviceErr *ServiceError
	if !errors.As(err, &serviceErr) || serviceErr.Code != "reason_required" {
		t.Fatalf("empty reason error = %v, want reason_required", err)
	}

	updated, err := service.IgnoreFinding(detail.Article.ID, target.ID, "已由法务确认该表述可接受", "审核员")
	if err != nil {
		t.Fatalf("IgnoreFinding() error = %v", err)
	}
	if updated.Stats.BlockingOpen != blockingBefore-1 {
		t.Fatalf("blocking count = %d, want %d", updated.Stats.BlockingOpen, blockingBefore-1)
	}
	if len(updated.Audits) != 1 || updated.Audits[0].Reason != "已由法务确认该表述可接受" {
		t.Fatalf("audit not recorded: %#v", updated.Audits)
	}
	finding := mustFinding(t, updated.Article.Findings, target.RuleID)
	if finding.Status != FindingIgnored || finding.IgnoreReason == "" || finding.IgnoredBy != "审核员" {
		t.Fatalf("ignored finding not persisted correctly: %#v", finding)
	}

	reloaded, err := OpenService(
		filepath.Join("..", "..", "data", "rules.json"),
		service.store.path,
		filepath.Join("..", "..", "data", "articles.json"),
	)
	if err != nil {
		t.Fatalf("reload service: %v", err)
	}
	persisted, err := reloaded.GetArticle(detail.Article.ID)
	if err != nil {
		t.Fatalf("GetArticle() after reload error = %v", err)
	}
	persistedFinding := mustFinding(t, persisted.Article.Findings, target.RuleID)
	if persistedFinding.Status != FindingIgnored || persistedFinding.IgnoreReason != "已由法务确认该表述可接受" {
		t.Fatalf("ignore reason lost after reload: %#v", persistedFinding)
	}
}

func TestUpdateArticleAutoSelectsAffectedChannels(t *testing.T) {
	service := newTestService(t)
	before, err := service.GetArticle("art-news-energy")
	if err != nil {
		t.Fatalf("GetArticle() error = %v", err)
	}
	title := "储能行业发布新一代储能方案"
	result, err := service.UpdateArticle(before.Article.ID, ArticleUpdate{Title: &title})
	if err != nil {
		t.Fatalf("UpdateArticle() error = %v", err)
	}
	if len(result.ChangedChannels) != 1 || result.ChangedChannels[0] != ChannelContent {
		t.Fatalf("changed channels = %#v, want content only", result.ChangedChannels)
	}
	if result.Run == nil || result.Run.Preserved < 1 {
		t.Fatalf("expected unaffected attachment finding to be preserved: %#v", result.Run)
	}
	if result.Run.ResolvedNow < 1 {
		t.Fatal("expected the clickbait finding to resolve")
	}
	clickbait := mustFinding(t, result.Detail.Article.Findings, "news-v2-title-clickbait")
	if clickbait.Status != FindingResolved {
		t.Fatalf("clickbait status = %s, want resolved", clickbait.Status)
	}
	attachment := mustFinding(t, result.Detail.Article.Findings, "news-v2-attachment-type")
	if attachment.Status != FindingOpen {
		t.Fatalf("attachment status = %s, want preserved open", attachment.Status)
	}

	attachments := []Attachment{{ID: "att-fixed", Name: "发布稿.pdf", Extension: "pdf", SizeKB: 400}}
	next, err := service.UpdateArticle(before.Article.ID, ArticleUpdate{Attachments: &attachments})
	if err != nil {
		t.Fatalf("attachment UpdateArticle() error = %v", err)
	}
	if len(next.ChangedChannels) != 1 || next.ChangedChannels[0] != ChannelAttachments {
		t.Fatalf("changed channels = %#v, want attachments only", next.ChangedChannels)
	}
	for _, ruleID := range next.Run.EvaluatedRuleIDs {
		if ruleID != "news-v2-attachment-type" {
			t.Fatalf("content rule %s ran during attachment-only update", ruleID)
		}
	}
	clickbait = mustFinding(t, next.Detail.Article.Findings, "news-v2-title-clickbait")
	if clickbait.Status != FindingResolved {
		t.Fatal("resolved finding was cleared by an attachment-only review")
	}
	attachment = mustFinding(t, next.Detail.Article.Findings, "news-v2-attachment-type")
	if attachment.Status != FindingResolved {
		t.Fatalf("attachment status = %s, want resolved after replacing with PDF", attachment.Status)
	}
}

func TestChangeTypeUsesNewRuleVersion(t *testing.T) {
	service := newTestService(t)
	before, err := service.GetArticle("art-news-energy")
	if err != nil {
		t.Fatalf("GetArticle() error = %v", err)
	}
	articleType := "marketing"
	result, err := service.UpdateArticle(before.Article.ID, ArticleUpdate{Type: &articleType})
	if err != nil {
		t.Fatalf("UpdateArticle() error = %v", err)
	}
	if result.Detail.RuleVersion.ID != "marketing-rules-v4" {
		t.Fatalf("rule version = %s, want marketing-rules-v4", result.Detail.RuleVersion.ID)
	}
	if len(result.ChangedChannels) != 2 {
		t.Fatalf("channels = %#v, want both channels after type change", result.ChangedChannels)
	}
	for _, finding := range result.Detail.Article.Findings {
		if finding.Status == FindingOpen && finding.RuleVersionID != "marketing-rules-v4" {
			t.Fatalf("open finding uses stale rule version: %#v", finding)
		}
	}
}

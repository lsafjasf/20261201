package classifier

import (
	"testing"
	"time"

	"churnlens/internal/domain"
)

func testUser() domain.User {
	return domain.User{
		ID: "U-TEST", Name: "测试用户", Company: "示例公司", ChurnDate: "2026-11-06",
		Signals: domain.Signals{
			BillingIncreasePct: 38,
			UsageDropPct:       62,
			SupportTickets:     2,
			FeatureRequests:    []string{"开放 API 批量导出", "缺少审批工作流"},
			CompetitorMentions: 1,
			NPS:                4,
			LastActiveDays:     18,
			Feedback:           "续费报价上涨太多，预算很难通过；API 和审批功能也一直没补齐。",
		},
	}
}

func TestAnalyzeSupportsMultipleReasons(t *testing.T) {
	got, err := Analyze(testUser(), DefaultConfig(), time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if got.PrimaryReason != "price" {
		t.Fatalf("primary reason = %q, want price", got.PrimaryReason)
	}
	var feature *domain.Reason
	for index := range got.Reasons {
		if got.Reasons[index].Code == "feature" {
			feature = &got.Reasons[index]
		}
	}
	if feature == nil {
		t.Fatal("expected feature to be classified as a secondary reason")
	}
	if feature.Rank < 2 {
		t.Fatalf("feature rank = %d, want a secondary rank", feature.Rank)
	}
	if len(feature.Evidence) == 0 {
		t.Fatal("expected feature evidence")
	}
	sources := map[string]bool{}
	for _, evidence := range feature.Evidence {
		sources[evidence.Source] = true
	}
	if !sources["rule"] || !sources["model"] {
		t.Fatalf("expected rule and model evidence, got %#v", sources)
	}
}

func TestRuleVersionChangesCanAddReason(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	oldResult, err := Analyze(testUser(), domain.EngineConfig{
		Strategy: StrategyHybrid, RuleVersion: RuleV202610, ModelVersion: ModelV2,
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	newResult, err := Analyze(testUser(), DefaultConfig(), now)
	if err != nil {
		t.Fatal(err)
	}
	if oldResult.Fingerprint() == newResult.Fingerprint() {
		t.Fatalf("expected engine upgrade to change reasons, both were %q", oldResult.Fingerprint())
	}
	if !containsReason(newResult, "feature") {
		t.Fatal("new engine should retain feature as a reason")
	}
}

func containsReason(classification domain.Classification, code string) bool {
	for _, reason := range classification.Reasons {
		if reason.Code == code {
			return true
		}
	}
	return false
}

package matcher

import (
	"strings"
	"testing"
)

func TestAnalyzeSupportsMatchingClaim(t *testing.T) {
	result := Analyze(
		"2025 年全球光伏新增装机约 600 GW，同比增长 18%{{cit-1}}。",
		[]string{
			"2025 年全球光伏新增装机约 600 GW，同比增长 18%。",
			"煤炭发电量同期下降。",
		},
	)
	if result.Relation != "support" {
		t.Fatalf("relation = %q, want support", result.Relation)
	}
	if !strings.Contains(result.Evidence, "600 GW") {
		t.Fatalf("unexpected evidence: %q", result.Evidence)
	}
	if result.Score < 0.5 {
		t.Fatalf("score = %.2f, want >= 0.5", result.Score)
	}
}

func TestAnalyzeDetectsNumericConflict(t *testing.T) {
	result := Analyze(
		"2025 年全球海上风电新增装机达到 8.0 GW。",
		[]string{
			"截至 2025 年底，全球海上风电累计装机达到 86 GW。",
			"全球风能理事会统计，2025 年全球海上风电新增装机为 6.9 GW，较上一年下降 12%。",
		},
	)
	if result.Relation != "conflict" {
		t.Fatalf("relation = %q, want conflict", result.Relation)
	}
	if !strings.Contains(result.Evidence, "新增装机") || !strings.Contains(result.Evidence, "6.9") {
		t.Fatalf("selected wrong evidence sentence: %q", result.Evidence)
	}
}

func TestAnalyzeMarksUnrelatedTextWeak(t *testing.T) {
	result := Analyze("氢能投资环比增长 34%。", []string{"欧洲天然气库存处于历史高位。"})
	if result.Relation != "weak" {
		t.Fatalf("relation = %q, want weak", result.Relation)
	}
}

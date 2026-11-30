package api

import (
	"testing"

	"churnlens/internal/domain"
)

func TestBuildDiffReportsEvidenceDirectionAndReasonChanges(t *testing.T) {
	oldEvidence := domain.Evidence{Source: "rule", Kind: "billing", Title: "旧依据", Detail: "旧内容"}
	newEvidence := domain.Evidence{Source: "model", Kind: "intent", Title: "新依据", Detail: "新内容"}
	from := domain.Classification{
		PrimaryReason: "feature",
		Reasons: []domain.Reason{
			{Code: "feature", Label: "功能与产品能力", Rank: 1, Score: 60,
				Evidence: []domain.Evidence{oldEvidence}},
		},
	}
	to := domain.Classification{
		PrimaryReason: "price",
		Reasons: []domain.Reason{
			{Code: "price", Label: "价格", Rank: 1, Score: 75,
				Evidence: []domain.Evidence{newEvidence}},
			{Code: "feature", Label: "功能与产品能力", Rank: 2, Score: 58,
				Evidence: []domain.Evidence{oldEvidence}},
		},
	}

	diff := buildDiff(from, to)
	if !diff.PrimaryChanged {
		t.Fatal("expected primary reason change")
	}
	if len(diff.AddedSecondary) != 1 || diff.AddedSecondary[0].Code != "feature" {
		t.Fatalf("added secondary = %#v", diff.AddedSecondary)
	}
	if len(diff.EvidenceAdded) != 1 || diff.EvidenceAdded[0].Items[0].Title != "新依据" {
		t.Fatalf("evidence added = %#v", diff.EvidenceAdded)
	}
	if len(diff.EvidenceRemoved) != 0 {
		t.Fatalf("evidence removed = %#v, want none", diff.EvidenceRemoved)
	}
}

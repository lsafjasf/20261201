package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

var fixedNow = time.Date(2026, 8, 1, 10, 0, 0, 0, time.FixedZone("CST", 8*60*60))

func newTestStore(t *testing.T) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"scenarios.json", "knowledge.json", "adoptions.json", "candidates.json"} {
		data, err := os.ReadFile(filepath.Join("data", name))
		if err != nil {
			t.Fatalf("read seed %s: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatalf("write temp seed %s: %v", name, err)
		}
	}
	store, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	store.now = func() time.Time { return fixedNow }
	return store, dir
}

func TestMatchSortsScenariosAndKeepsConflictingVersions(t *testing.T) {
	store, _ := newTestStore(t)
	message := "课程还没开课，我现在申请退款还来得及吗？当时承诺 7 天无理由，另外企业发票抬头也填错了。"
	result := store.Match(message)

	if len(result.Scenarios) < 2 {
		t.Fatalf("expected multiple scenarios, got %d", len(result.Scenarios))
	}
	if result.Scenarios[0].Scenario.ID != "refund" {
		t.Fatalf("expected refund scenario first, got %s", result.Scenarios[0].Scenario.ID)
	}
	if result.ConflictCount != 1 {
		t.Fatalf("expected one conflict group, got %d", result.ConflictCount)
	}

	var refundGroup *ResultGroup
	for i := range result.Scenarios[0].Groups {
		if result.Scenarios[0].Groups[i].QuestionID == "q-refund-window" {
			refundGroup = &result.Scenarios[0].Groups[i]
			break
		}
	}
	if refundGroup == nil {
		t.Fatal("refund question missing from match result")
	}
	if !refundGroup.Conflict || len(refundGroup.Responses) != 2 {
		t.Fatalf("expected two side-by-side versions, got conflict=%v count=%d", refundGroup.Conflict, len(refundGroup.Responses))
	}
	versions := map[string]bool{}
	for _, response := range refundGroup.Responses {
		versions[response.PolicyVersion] = true
		if response.Reference == "" {
			t.Fatal("matched response lost reference")
		}
	}
	if !versions["v3.1"] || !versions["v4.0"] {
		t.Fatalf("expected v3.1 and v4.0, got %v", versions)
	}
	if result.Model.Provider != mockProvider {
		t.Fatalf("expected local mock provider, got %s", result.Model.Provider)
	}
}

func TestAdoptionPreservesReferenceVersionAndSnapshot(t *testing.T) {
	store, dir := newTestStore(t)
	adoption, err := store.Adopt("kn-rf-window-v40", "客户想确认退款期限", "陈然")
	if err != nil {
		t.Fatalf("Adopt: %v", err)
	}
	if adoption.Reference != "KB-REF-2025-040" || adoption.PolicyVersion != "v4.0" {
		t.Fatalf("reference/version not preserved: %+v", adoption)
	}
	if adoption.AnswerSnapshot != store.knowledge[1].Answer {
		t.Fatal("answer snapshot differs from selected knowledge")
	}
	if adoption.ReviewStatus != "current" {
		t.Fatalf("latest version should be current, got %s", adoption.ReviewStatus)
	}

	reloaded, err := NewStore(dir)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	found := false
	for _, item := range reloaded.Bootstrap().Adoptions {
		if item.ID == adoption.ID {
			found = true
			if item.Reference != adoption.Reference || item.PolicyVersion != adoption.PolicyVersion {
				t.Fatal("reloaded adoption lost reference or version")
			}
		}
	}
	if !found {
		t.Fatal("adoption was not persisted")
	}
}

func TestPublishMarksHistoricalRepliesForReview(t *testing.T) {
	store, dir := newTestStore(t)
	before := store.Bootstrap()
	oldReviews := 0
	for _, adoption := range before.Adoptions {
		if adoption.QuestionID == "q-refund-window" && adoption.ReviewStatus == "needs_review" {
			oldReviews++
		}
	}

	result, err := store.Publish(PublishInput{
		QuestionID: "q-refund-window",
		Content:    "新版退款说明：以首次开课时间计算 7 个自然日，审核时限调整为 48 小时。",
		Summary:    "退款期限口径统一，审核时限调整为 48 小时。",
		Owner:      "政策运营 · 测试",
	})
	if err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if result.PreviousVersion != "v4.0" || result.Knowledge.PolicyVersion != "v4.1" {
		t.Fatalf("unexpected version transition: %s -> %s", result.PreviousVersion, result.Knowledge.PolicyVersion)
	}
	if result.ReviewCount != 1 {
		t.Fatalf("expected one affected reply, got %d", result.ReviewCount)
	}
	if !result.Knowledge.UpdatedAt.Equal(fixedNow) {
		t.Fatalf("update time not recorded: %s", result.Knowledge.UpdatedAt)
	}

	after := store.Bootstrap()
	for _, entry := range after.Knowledge {
		if entry.QuestionID == "q-refund-window" && entry.ID != result.Knowledge.ID && entry.Status != "superseded" {
			t.Fatalf("old version %s should be superseded, got %s", entry.PolicyVersion, entry.Status)
		}
	}
	for _, adoption := range after.Adoptions {
		if adoption.QuestionID == "q-refund-window" && adoption.ReviewStatus != "needs_review" {
			t.Fatalf("historical reply %s was not marked for review", adoption.ID)
		}
	}
	if oldReviews > len(after.Adoptions) {
		t.Fatal("invalid review count")
	}

	match := store.Match("课程退款期限怎么算？")
	for _, scenario := range match.Scenarios {
		for _, group := range scenario.Groups {
			if group.QuestionID == "q-refund-window" {
				if group.Conflict || len(group.Responses) != 1 || group.Responses[0].PolicyVersion != "v4.1" {
					t.Fatalf("published version should replace conflict, got %+v", group)
				}
			}
		}
	}

	reloaded, err := NewStore(dir)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	foundNew := false
	for _, entry := range reloaded.knowledge {
		if entry.ID == result.Knowledge.ID {
			foundNew = true
			if !entry.UpdatedAt.Equal(fixedNow) {
				t.Fatal("new version update time was not persisted")
			}
		}
	}
	if !foundNew {
		t.Fatal("new version was not persisted")
	}
}

func TestCandidateRequiresExplicitVersionOnConflict(t *testing.T) {
	store, _ := newTestStore(t)
	_, err := store.SubmitCandidate(CandidateInput{
		QuestionID: "q-refund-window",
		Content:    "候选应答内容足够长，可用于知识运营审核。",
	})
	if err == nil {
		t.Fatal("expected explicit version requirement for conflicting question")
	}

	candidate, err := store.SubmitCandidate(CandidateInput{
		QuestionID:  "q-refund-window",
		KnowledgeID: "kn-rf-window-v31",
		Content:     "建议明确首次开课时间的计算口径，并提示审核与到账时效。",
		Note:        "基于 v3.1 的人工选择",
		SubmittedBy: "陈然",
	})
	if err != nil {
		t.Fatalf("SubmitCandidate: %v", err)
	}
	if candidate.PolicyVersion != "v3.1" || candidate.Reference != "KB-REF-2024-031" {
		t.Fatalf("candidate lost selected version: %+v", candidate)
	}
	if !candidate.SubmittedAt.Equal(fixedNow) || candidate.Status != "pending_review" {
		t.Fatalf("candidate timestamp/status incorrect: %+v", candidate)
	}
}

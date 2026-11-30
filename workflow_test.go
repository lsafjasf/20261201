package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	dataDir := t.TempDir()
	for _, name := range []string{"orders.json", "policies.json", "reviews.json"} {
		payload, err := os.ReadFile(filepath.Join("data", name))
		if err != nil {
			t.Fatalf("read fixture %s: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(dataDir, name), payload, 0o644); err != nil {
			t.Fatalf("write fixture %s: %v", name, err)
		}
	}
	store, err := NewStore(dataDir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	fixedNow, err := time.Parse(time.RFC3339, "2026-12-01T12:00:00+08:00")
	if err != nil {
		t.Fatal(err)
	}
	store.now = func() time.Time { return fixedNow }
	if _, err := store.InitializeReviews("系统初始化"); err != nil {
		t.Fatalf("InitializeReviews: %v", err)
	}
	return store
}

func TestInitialAssessmentKeepsRulesAndModelIndependent(t *testing.T) {
	store := newTestStore(t)

	eligible, err := store.Detail("ORD-2026-1001")
	if err != nil {
		t.Fatal(err)
	}
	if eligible.CurrentReview == nil {
		t.Fatal("expected initial review")
	}
	if len(eligible.CurrentReview.Rules.Hits) != 0 || !eligible.CurrentReview.Rules.Passed {
		t.Fatalf("expected clean rules, got %#v", eligible.CurrentReview.Rules.Hits)
	}
	if eligible.CurrentReview.Model.Provider != "local-mock" || eligible.CurrentReview.Model.Suggestion != "approve" {
		t.Fatalf("unexpected model suggestion: %#v", eligible.CurrentReview.Model)
	}
	if !eligible.CurrentReview.EvidenceCompleteness.Complete {
		t.Fatal("expected complete evidence")
	}

	exception, err := store.Detail("ORD-2026-1002")
	if err != nil {
		t.Fatal(err)
	}
	if !hasRuleHit(exception.CurrentReview.Rules, "POLICY_EXCEPTION") {
		t.Fatal("expected digital-goods policy exception")
	}
	if !exception.CurrentReview.ManualRequired || exception.CurrentReview.Model.Suggestion != "manual" {
		t.Fatal("policy exception must enter manual judgment")
	}

	conflict, err := store.Detail("ORD-2026-1003")
	if err != nil {
		t.Fatal(err)
	}
	if !hasRuleHit(conflict.CurrentReview.Rules, "EVIDENCE_CONFLICT") {
		t.Fatal("expected conflicting evidence hit")
	}
	if !hasRuleHit(conflict.CurrentReview.Rules, "EVIDENCE_INCOMPLETE") {
		t.Fatal("expected incomplete evidence hit")
	}
	if conflict.CurrentReview.EvidenceCompleteness.ConflictingCount != 1 {
		t.Fatalf("expected one conflicting material, got %d", conflict.CurrentReview.EvidenceCompleteness.ConflictingCount)
	}

	expired, err := store.Detail("ORD-2026-1004")
	if err != nil {
		t.Fatal(err)
	}
	if !hasRuleHit(expired.CurrentReview.Rules, "POLICY_WINDOW") {
		t.Fatal("expected refund-window hit")
	}
	if expired.CurrentReview.PolicyVersion != "P-2026.10" {
		t.Fatalf("order must retain its bound policy version, got %s", expired.CurrentReview.PolicyVersion)
	}
	if expired.CurrentReview.Model.Suggestion != "reject" {
		t.Fatalf("expected reject suggestion, got %s", expired.CurrentReview.Model.Suggestion)
	}
}

func TestReReviewAfterEvidenceKeepsPreviousOpinionAndVersion(t *testing.T) {
	store := newTestStore(t)
	orderID := "ORD-2026-1003"

	first, err := store.Decide(orderID, DecisionInput{
		Outcome:  OutcomeReject,
		Operator: "王审核",
		Opinion:  "订单凭证金额冲突，先拒绝并通知补充正确凭证。",
	})
	if err != nil {
		t.Fatalf("first decision: %v", err)
	}
	if first.Version != 1 || first.Decision == nil {
		t.Fatalf("unexpected first review: %#v", first)
	}

	if _, err := store.AddEvidence(orderID, AddEvidenceInput{
		Kind:     "invoice",
		State:    EvidenceValid,
		FileName: "corrected-invoice.pdf",
		Note:     "补开正确金额凭证，1,280 元与订单一致",
		AddedBy:  "顾言川",
	}); err != nil {
		t.Fatalf("add invoice: %v", err)
	}
	if _, err := store.AddEvidence(orderID, AddEvidenceInput{
		Kind:     "damage_photo",
		State:    EvidenceValid,
		FileName: "headset-damage.jpg",
		Note:     "耳机接口处破损",
		AddedBy:  "顾言川",
	}); err != nil {
		t.Fatalf("add damage photo: %v", err)
	}

	staleDetail, err := store.Detail(orderID)
	if err != nil {
		t.Fatal(err)
	}
	if !staleDetail.ReviewStale {
		t.Fatal("evidence update should make current snapshot stale")
	}

	second, err := store.ReReview(orderID, ReReviewInput{Operator: "李复核"})
	if err != nil {
		t.Fatalf("re-review: %v", err)
	}
	if second.Version != 2 || second.PreviousReviewID != first.ID {
		t.Fatalf("expected V2 linked to V1, got %#v", second)
	}
	if !second.EvidenceCompleteness.Complete {
		t.Fatal("supplemented evidence should be complete")
	}
	if !hasRuleHit(second.Rules, "EVIDENCE_CONFLICT") || !second.ManualRequired {
		t.Fatal("residual conflict must still require manual judgment")
	}

	if _, err := store.Decide(orderID, DecisionInput{
		Outcome:  OutcomeApprove,
		Operator: "李复核",
		Opinion:  "已核验补开凭证与破损照片，冲突已解释，予以通过。",
	}); err != nil {
		t.Fatalf("second decision: %v", err)
	}

	reloaded, err := NewStore(store.dir)
	if err != nil {
		t.Fatalf("reload store: %v", err)
	}
	detail, err := reloaded.Detail(orderID)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Reviews) != 2 {
		t.Fatalf("expected two archived versions, got %d", len(detail.Reviews))
	}
	version1 := detail.Reviews[1]
	version2 := detail.Reviews[0]
	if version1.Version != 1 || version1.Decision == nil || version1.Decision.Operator != "王审核" {
		t.Fatalf("previous decision was lost: %#v", version1.Decision)
	}
	if version1.Decision.Opinion != "订单凭证金额冲突，先拒绝并通知补充正确凭证。" {
		t.Fatalf("previous opinion changed: %q", version1.Decision.Opinion)
	}
	if version2.Version != 2 || version2.Decision == nil || version2.Decision.Operator != "李复核" {
		t.Fatalf("new decision missing: %#v", version2.Decision)
	}
	if version1.Status != ReviewRejected || version2.Status != ReviewApproved {
		t.Fatalf("unexpected version statuses: V1=%s V2=%s", version1.Status, version2.Status)
	}
}

func TestDecisionValidationAndStaleSnapshotGuard(t *testing.T) {
	store := newTestStore(t)
	orderID := "ORD-2026-1003"

	if _, err := store.Decide(orderID, DecisionInput{
		Outcome: OutcomeReject, Operator: "", Opinion: "缺操作者",
	}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("expected invalid operator error, got %v", err)
	}
	if _, err := store.Decide(orderID, DecisionInput{
		Outcome: OutcomeReject, Operator: "王审核", Opinion: "",
	}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("expected invalid opinion error, got %v", err)
	}
	if _, err := store.Decide(orderID, DecisionInput{
		Outcome: OutcomeApprove, Operator: "王审核", Opinion: "材料未补齐",
	}); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected incomplete-evidence approval block, got %v", err)
	}

	if _, err := store.AddEvidence(orderID, AddEvidenceInput{
		Kind:     "damage_photo",
		State:    EvidenceValid,
		FileName: "damage.jpg",
		AddedBy:  "顾言川",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Decide(orderID, DecisionInput{
		Outcome: OutcomeReject, Operator: "王审核", Opinion: "材料刚刚更新",
	}); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected stale snapshot guard, got %v", err)
	}
}

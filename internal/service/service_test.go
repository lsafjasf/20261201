package service

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"inbox/internal/archive"
	"inbox/internal/model"
	"inbox/internal/store"
)

func newTestService(t *testing.T) (*Service, string) {
	t.Helper()
	root := t.TempDir()
	st, err := store.Open(filepath.Join(root, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	return New(st, archive.NewFS(root)), root
}

func mustIngest(t *testing.T, svc *Service, name, body string) *model.Document {
	t.Helper()
	doc, err := svc.Ingest(IngestRequest{Name: name, Body: body})
	if err != nil {
		t.Fatalf("ingest %q: %v", name, err)
	}
	return doc
}

func findResult(t *testing.T, batch *model.Batch, docID string) *model.ItemResult {
	t.Helper()
	for i := range batch.Results {
		if batch.Results[i].DocumentID == docID {
			return &batch.Results[i]
		}
	}
	t.Fatalf("result for %s not found in batch %s", docID, batch.ID)
	return nil
}

func TestBatchLifecycleSuccessAndRollback(t *testing.T) {
	svc, root := newTestService(t)

	docA := mustIngest(t, svc, "invoice-a.pdf", "invoice payment billing receipt")
	docB := mustIngest(t, svc, "resume-b.txt", "candidate resume onboarding payroll")

	batch, err := svc.CreateBatch([]string{docA.ID, docB.ID})
	if err != nil {
		t.Fatal(err)
	}
	if batch.ID != "BATCH-000001" {
		t.Fatalf("unexpected stable batch ID %q", batch.ID)
	}

	run, err := svc.RunBatch(batch.ID)
	if err != nil {
		t.Fatal(err)
	}
	if run.Status != model.BatchCompleted {
		t.Fatalf("status = %q, want completed", run.Status)
	}
	for _, result := range run.Results {
		if result.Status != model.ItemArchived {
			t.Fatalf("item %s status = %q, want archived", result.DocumentID, result.Status)
		}
	}

	// Payloads moved out of the inbox into archive directories.
	if entries, _ := os.ReadDir(filepath.Join(root, "inbox")); len(entries) != 0 {
		t.Fatalf("inbox should be empty after archive, got %d files", len(entries))
	}

	rolled, err := svc.RollbackBatch(batch.ID)
	if err != nil {
		t.Fatal(err)
	}
	if rolled.Status != model.BatchRolledBack {
		t.Fatalf("status = %q, want rolled_back", rolled.Status)
	}
	if entries, _ := os.ReadDir(filepath.Join(root, "inbox")); len(entries) != 2 {
		t.Fatalf("inbox should hold 2 restored files, got %d", len(entries))
	}
	doc, _ := svc.GetDocument(docA.ID)
	if doc.Status != "inbox" {
		t.Fatalf("document status = %q, want inbox after rollback", doc.Status)
	}

	// A rolled-back batch is closed.
	if _, err := svc.RunBatch(batch.ID); !errors.Is(err, ErrBatchClosed) {
		t.Fatalf("retry after rollback: want ErrBatchClosed, got %v", err)
	}
}

func TestDuplicateSameNameAndConflict(t *testing.T) {
	svc, _ := newTestService(t)

	first := mustIngest(t, svc, "report.txt", "shared identical body")
	dup := mustIngest(t, svc, "report-copy.txt", "shared identical body")
	sameName := mustIngest(t, svc, "report.txt", "different content but reused name")
	conflict := mustIngest(t, svc, "invoice-x.pdf", "contract terms under review")

	if !contains(dup.Issues, model.IssueDuplicate) {
		t.Fatalf("expected duplicate issue on %s, got %v", dup.ID, dup.Issues)
	}
	if !contains(sameName.Issues, model.IssueSameName) {
		t.Fatalf("expected same_name issue on %s, got %v", sameName.ID, sameName.Issues)
	}

	batch, err := svc.CreateBatch([]string{first.ID, dup.ID, sameName.ID, conflict.ID})
	if err != nil {
		t.Fatal(err)
	}
	run, err := svc.RunBatch(batch.ID)
	if err != nil {
		t.Fatal(err)
	}

	if r := findResult(t, run, dup.ID); r.Status != model.ItemSkipped || r.Issue != model.IssueDuplicate {
		t.Fatalf("duplicate handling wrong: %+v", r)
	}
	if r := findResult(t, run, sameName.ID); r.Status != model.ItemArchived || r.Issue != model.IssueSameName {
		t.Fatalf("same-name handling wrong: %+v", r)
	}
	if r := findResult(t, run, conflict.ID); r.Status != model.ItemReview || r.TargetDir != model.ReviewDir {
		t.Fatalf("conflict should route to review: %+v", r)
	}
	if r := findResult(t, run, first.ID); r.Status != model.ItemArchived {
		t.Fatalf("first document should archive normally: %+v", r)
	}
}

func TestPartialFailureRetryAndPreservedResults(t *testing.T) {
	svc, root := newTestService(t)

	good := mustIngest(t, svc, "note.txt", "generic content")
	bad := mustIngest(t, svc, "ops__fail__.csv", "deploy incident report")

	batch, err := svc.CreateBatch([]string{good.ID, bad.ID})
	if err != nil {
		t.Fatal(err)
	}
	run, err := svc.RunBatch(batch.ID)
	if err != nil {
		t.Fatal(err)
	}
	if run.Status != model.BatchPartial {
		t.Fatalf("status = %q, want partial", run.Status)
	}

	goodResult := findResult(t, run, good.ID)
	badResult := findResult(t, run, bad.ID)
	if goodResult.Status != model.ItemArchived {
		t.Fatalf("good item should stay archived: %+v", goodResult)
	}
	if badResult.Status != model.ItemFailed || badResult.Reason == "" {
		t.Fatalf("bad item should record failure reason: %+v", badResult)
	}

	// Retry without fixing anything: failure persists, success is preserved.
	retry, err := svc.RunBatch(batch.ID)
	if err != nil {
		t.Fatal(err)
	}
	if findResult(t, retry, good.ID).Attempts != 1 {
		t.Fatal("already-archived item must not be retried")
	}
	if r := findResult(t, retry, bad.ID); r.Attempts != 2 || r.Status != model.ItemFailed {
		t.Fatalf("failed item should be retried and still fail: %+v", r)
	}

	// Resolve the underlying problem by removing the deterministic fail marker,
	// then retry: the previously failed item now archives while the already
	// archived item stays untouched.
	if err := os.Remove(filepath.Join(root, "inbox", bad.ID+"__ops__fail__.csv")); err != nil {
		t.Fatal(err)
	}
	if err := svc.fs.WriteInbox(bad.ID, "ops-report.csv", "deploy incident report"); err != nil {
		t.Fatal(err)
	}
	if err := svc.store.Mutate(func(state *model.State) error {
		state.Documents[bad.ID].Name = "ops-report.csv"
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	recovered, err := svc.RunBatch(batch.ID)
	if err != nil {
		t.Fatal(err)
	}
	if recovered.Status != model.BatchCompleted {
		t.Fatalf("status after recovery = %q, want completed", recovered.Status)
	}
	if r := findResult(t, recovered, bad.ID); r.Status != model.ItemArchived || r.Attempts != 3 {
		t.Fatalf("failed item should recover on retry: %+v", r)
	}
	if r := findResult(t, recovered, good.ID); r.Attempts != 1 {
		t.Fatal("archived item must be preserved and never reprocessed")
	}

	history, _ := svc.GetBatch(batch.ID)
	if history.ID != batch.ID || len(history.Results) != 2 {
		t.Fatal("original partial batch history must be preserved")
	}

	// Rolling back a recovered batch returns both payloads to the inbox.
	if _, err := svc.RollbackBatch(batch.ID); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(filepath.Join(root, "inbox")); len(entries) != 2 {
		t.Fatalf("inbox should hold 2 restored files, got %d", len(entries))
	}
}

func contains(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}

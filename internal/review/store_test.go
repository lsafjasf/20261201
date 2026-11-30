package review

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestTaskLifecyclePersistsAcrossReload(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "nested", "reviews.json")
	store, err := NewStore(path)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}

	task, err := store.CreateTask(CreateTaskInput{
		Repository: "  acme/payments  ",
		Branch:     " feature/retry ",
		Baseline:   " main ",
	})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if task.Status != StatusQueued {
		t.Fatalf("created status = %q, want queued", task.Status)
	}
	if task.Repository != "acme/payments" || task.Branch != "feature/retry" || task.Baseline != "main" {
		t.Fatalf("input was not trimmed: %+v", task)
	}

	processing, found, err := store.ClaimNextTask()
	if err != nil || !found {
		t.Fatalf("ClaimNextTask: found=%v err=%v", found, err)
	}
	if processing.ID != task.ID || processing.Status != StatusProcessing || processing.StartedAt == nil {
		t.Fatalf("unexpected claimed task: %+v", processing)
	}

	completed, err := store.CompleteTask(task.ID, []Finding{
		{File: "main.go", Line: 12, Severity: "high", Title: "one", Description: "first"},
		{File: "main.go", Line: 20, Severity: "low", Title: "two", Description: "second"},
	})
	if err != nil {
		t.Fatalf("CompleteTask: %v", err)
	}
	if completed.Status != StatusCompleted || completed.CompletedAt == nil {
		t.Fatalf("unexpected completed task: %+v", completed)
	}
	if len(completed.Findings) != 2 || completed.Findings[0].Decision != DecisionPending {
		t.Fatalf("unexpected findings: %+v", completed.Findings)
	}
	findingID := completed.Findings[0].ID

	updated, finding, err := store.SetFindingDecision(task.ID, findingID, DecisionAccepted)
	if err != nil {
		t.Fatalf("SetFindingDecision: %v", err)
	}
	if finding.Decision != DecisionAccepted || finding.DecidedAt == nil {
		t.Fatalf("unexpected finding decision: %+v", finding)
	}
	if summary := updated.Summary(); summary.Accepted != 1 || summary.Pending != 1 {
		t.Fatalf("unexpected summary: %+v", summary)
	}

	reloaded, err := NewStore(path)
	if err != nil {
		t.Fatalf("reload NewStore: %v", err)
	}
	persisted, err := reloaded.GetTask(task.ID)
	if err != nil {
		t.Fatalf("GetTask after reload: %v", err)
	}
	if persisted.Status != StatusCompleted {
		t.Fatalf("persisted status = %q, want completed", persisted.Status)
	}
	if got := persisted.Findings[0].Decision; got != DecisionAccepted {
		t.Fatalf("persisted decision = %q, want accepted", got)
	}
}

func TestRequeueInterruptedTask(t *testing.T) {
	t.Parallel()

	store, err := NewStore(filepath.Join(t.TempDir(), "reviews.json"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	task, err := store.CreateTask(CreateTaskInput{Repository: "acme/app", Branch: "dev", Baseline: "main"})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if _, found, err := store.ClaimNextTask(); err != nil || !found {
		t.Fatalf("ClaimNextTask: found=%v err=%v", found, err)
	}
	if err := store.RequeueInterrupted(); err != nil {
		t.Fatalf("RequeueInterrupted: %v", err)
	}

	requeued, err := store.GetTask(task.ID)
	if err != nil {
		t.Fatalf("GetTask: %v", err)
	}
	if requeued.Status != StatusQueued || requeued.StartedAt != nil {
		t.Fatalf("interrupted task was not requeued: %+v", requeued)
	}
}

func TestStoreRejectsInvalidOperations(t *testing.T) {
	t.Parallel()

	store, err := NewStore(filepath.Join(t.TempDir(), "reviews.json"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	if _, err := store.CreateTask(CreateTaskInput{Repository: " "}); !errors.Is(err, ErrInvalidTaskInput) {
		t.Fatalf("CreateTask error = %v, want ErrInvalidTaskInput", err)
	}

	task, err := store.CreateTask(CreateTaskInput{Repository: "acme/app", Branch: "dev", Baseline: "main"})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if _, _, err := store.SetFindingDecision(task.ID, "missing", DecisionAccepted); !errors.Is(err, ErrConflict) {
		t.Fatalf("decision before completion error = %v, want ErrConflict", err)
	}

	if _, found, err := store.ClaimNextTask(); err != nil || !found {
		t.Fatalf("ClaimNextTask: found=%v err=%v", found, err)
	}
	completed, err := store.CompleteTask(task.ID, []Finding{{File: "main.go", Line: 1}})
	if err != nil {
		t.Fatalf("CompleteTask: %v", err)
	}
	if _, _, err := store.SetFindingDecision(task.ID, completed.Findings[0].ID, "maybe"); !errors.Is(err, ErrInvalidDecision) {
		t.Fatalf("invalid decision error = %v, want ErrInvalidDecision", err)
	}
}

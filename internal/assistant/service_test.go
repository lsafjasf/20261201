package assistant

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"eventprep/internal/domain"
	"eventprep/internal/store"
)

func TestRunSurvivesReloadAndRequiresConfirmation(t *testing.T) {
	dataPath := filepath.Join(t.TempDir(), "runs.json")
	runStore := openTestStore(t, dataPath)
	service := newTestService(t, runStore)

	run, err := service.CreateRun(domain.PlanInput{
		Theme:  "秋季产品发布会",
		Date:   "2026-12-18",
		Budget: 20000,
	})
	if err != nil {
		t.Fatalf("CreateRun() error = %v", err)
	}
	if run.Status != domain.RunAwaitingConfirmation {
		t.Fatalf("status = %q, want %q", run.Status, domain.RunAwaitingConfirmation)
	}
	if !run.ReadyToConfirm() {
		t.Fatal("run should be ready to confirm")
	}
	if run.Schedule != nil {
		t.Fatal("schedule must remain empty before confirmation")
	}
	if run.Plan == nil || run.Plan.Room == nil {
		t.Fatal("room should be selected")
	}
	if len(run.ToolCalls) != 2 {
		t.Fatalf("tool calls = %d, want 2", len(run.ToolCalls))
	}

	reopenedStore := openTestStore(t, dataPath)
	reopened := newTestService(t, reopenedStore)
	loaded, err := reopened.GetRun(run.ID)
	if err != nil {
		t.Fatalf("GetRun() after reload error = %v", err)
	}
	if !loaded.ReadyToConfirm() || loaded.Plan.Room == nil {
		t.Fatal("persisted run should still be ready to confirm with its room")
	}

	completed, err := reopened.ConfirmRun(run.ID)
	if err != nil {
		t.Fatalf("ConfirmRun() error = %v", err)
	}
	if completed.Status != domain.RunCompleted || completed.Schedule == nil {
		t.Fatalf("completed run = status %q, schedule %v", completed.Status, completed.Schedule)
	}
	if completed.Schedule.Location != "星港厅 · B 座 2F" {
		t.Fatalf("schedule location = %q", completed.Schedule.Location)
	}
}

func TestFailedStepCanBeRetriedBeforeConfirmation(t *testing.T) {
	dataPath := filepath.Join(t.TempDir(), "runs.json")
	service := newTestService(t, openTestStore(t, dataPath))

	run, err := service.CreateRun(domain.PlanInput{
		Theme:           "年度共创工作坊",
		Date:            "2026-12-20",
		Budget:          12000,
		SimulateFailure: true,
	})
	if err != nil {
		t.Fatalf("CreateRun() error = %v", err)
	}
	if run.Status != domain.RunActionRequired {
		t.Fatalf("status = %q, want %q", run.Status, domain.RunActionRequired)
	}
	materials := run.Step("materials")
	if materials.Status != domain.StepFailed || materials.Error == "" {
		t.Fatalf("materials step = %+v, want a failed step with an error", materials)
	}
	if _, err := service.ConfirmRun(run.ID); err == nil {
		t.Fatal("ConfirmRun() should fail while a prerequisite step is failed")
	} else {
		var conflict *ConflictError
		if !errors.As(err, &conflict) {
			t.Fatalf("ConfirmRun() error type = %T, want ConflictError", err)
		}
	}

	retried, err := service.RetryStep(run.ID, "materials")
	if err != nil {
		t.Fatalf("RetryStep() error = %v", err)
	}
	if retried.Status != domain.RunAwaitingConfirmation || !retried.ReadyToConfirm() {
		t.Fatalf("retried status = %q, ready = %v", retried.Status, retried.ReadyToConfirm())
	}
	if retried.Step("materials").Attempts != 2 {
		t.Fatalf("attempts = %d, want 2", retried.Step("materials").Attempts)
	}

	completed, err := service.ConfirmRun(run.ID)
	if err != nil {
		t.Fatalf("ConfirmRun() after retry error = %v", err)
	}
	if completed.Status != domain.RunCompleted {
		t.Fatalf("status after confirm = %q", completed.Status)
	}
}

func openTestStore(t *testing.T, path string) *store.Store {
	t.Helper()
	runStore, err := store.Open(path)
	if err != nil {
		t.Fatalf("store.Open() error = %v", err)
	}
	return runStore
}

func newTestService(t *testing.T, runStore *store.Store) *Service {
	t.Helper()
	service := NewService(runStore, []domain.Room{
		{ID: "room-cedar", Name: "云杉厅", Capacity: 20, Location: "A 座 3F", Price: 2600, Layout: "剧院式"},
		{ID: "room-lake", Name: "蓝湖厅", Capacity: 36, Location: "A 座 5F · 临窗", Price: 4200, Layout: "岛式"},
		{ID: "room-harbor", Name: "星港厅", Capacity: 60, Location: "B 座 2F", Price: 6800, Layout: "剧院式 / 岛式"},
	}, []domain.MaterialSpec{
		{ID: "backdrop", Name: "主视觉背景板", Category: "视觉", Unit: "套", UnitPrice: 1200, QuantityMode: "fixed", FixedQuantity: 1, Essential: true},
		{ID: "badge", Name: "胸牌", Category: "接待", Unit: "份", UnitPrice: 8, QuantityMode: "attendee", Essential: true},
		{ID: "gift", Name: "伴手礼", Category: "礼赠", Unit: "份", UnitPrice: 42, QuantityMode: "attendee"},
	})
	service.now = func() time.Time {
		return time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	}
	return service
}

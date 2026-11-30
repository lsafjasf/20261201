package store

import (
	"errors"
	"path/filepath"
	"testing"

	"content-calendar/internal/model"
)

func openTempDB(t *testing.T) *DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "calendar.json")
	db, err := Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	return db
}

func TestCreateAndPersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "calendar.json")
	db, err := Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	created, err := db.Create(TaskInput{
		Title: "临时任务", Type: model.TypeAsset,
		PlannedDate: "2026-12-20", Dependencies: []string{"T001"},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.OriginalDate != "2026-12-20" {
		t.Errorf("original date = %s", created.OriginalDate)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	got, err := reopened.Get(created.ID)
	if err != nil {
		t.Fatalf("get after reopen: %v", err)
	}
	if got.Title != "临时任务" || len(got.Dependencies) != 1 {
		t.Errorf("persisted task mismatch: %+v", got)
	}
}

func TestCycleRejected(t *testing.T) {
	db := openTempDB(t)
	// Seed chain T001 -> T002 -> T003; making T001 depend on T003 cycles.
	_, err := db.Update("T001", TaskInput{
		Title: "x", Type: model.TypeAsset, PlannedDate: "2026-12-01",
		Dependencies: []string{"T003"},
	})
	if err != ErrCycle {
		t.Fatalf("want ErrCycle, got %v", err)
	}
}

func TestSelfAndUnknownDependencyRejected(t *testing.T) {
	db := openTempDB(t)
	_, err := db.Update("T001", TaskInput{
		Title: "x", Type: model.TypeAsset, PlannedDate: "2026-12-01",
		Dependencies: []string{"T001"},
	})
	if err != ErrSelfDep {
		t.Fatalf("want ErrSelfDep, got %v", err)
	}
	_, err = db.Update("T001", TaskInput{
		Title: "x", Type: model.TypeAsset, PlannedDate: "2026-12-01",
		Dependencies: []string{"GHOST"},
	})
	if !errors.Is(err, ErrUnknownDep) {
		t.Fatalf("want ErrUnknownDep, got %v", err)
	}
}

func TestLockBlocksApplyDates(t *testing.T) {
	db := openTempDB(t)
	if _, err := db.SetLock("T005", true, ""); err != nil {
		t.Fatalf("lock: %v", err)
	}
	applied, skipped, err := db.ApplyDates([]DateMove{
		{TaskID: "T005", Date: "2026-12-20"},
		{TaskID: "T006", Date: "2026-12-20"},
	})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if len(applied) != 1 || applied[0] != "T006" {
		t.Errorf("applied = %v", applied)
	}
	if len(skipped) != 1 || skipped[0] != "T005" {
		t.Errorf("skipped = %v", skipped)
	}
	t5, _ := db.Get("T005")
	if t5.PlannedDate != "2026-12-08" || t5.LockedDate != "2026-12-08" {
		t.Errorf("locked task mutated: %+v", t5)
	}
	t6, _ := db.Get("T006")
	if t6.PlannedDate != "2026-12-20" || t6.OriginalDate != "2026-12-03" {
		t.Errorf("original date not retained: %+v", t6)
	}
}

func TestDeleteRemovesReferences(t *testing.T) {
	db := openTempDB(t)
	if err := db.Delete("T001"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	t2, err := db.Get("T002")
	if err != nil {
		t.Fatalf("get T002: %v", err)
	}
	if len(t2.Dependencies) != 0 {
		t.Errorf("dangling reference: %+v", t2.Dependencies)
	}
	if _, err := db.Get("T001"); err != ErrNotFound {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

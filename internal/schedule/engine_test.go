package schedule

import (
	"testing"

	"content-calendar/internal/model"
)

func mkTask(id, date string, deps ...string) *model.Task {
	return &model.Task{
		ID: id, Title: id, Type: model.TypePublishing,
		Status: model.StatusPlanned, PlannedDate: date, OriginalDate: date,
		Dependencies: deps,
	}
}

func TestPreviewPropagatesChain(t *testing.T) {
	tasks := []*model.Task{
		mkTask("A", "2026-12-01"),
		mkTask("B", "2026-12-02", "A"),
		mkTask("C", "2026-12-03", "B"),
	}
	e := New()
	res, err := e.Preview(tasks, "A", "2026-12-08")
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if len(res.Changes) != 2 {
		t.Fatalf("want 2 changes, got %d: %+v", len(res.Changes), res.Changes)
	}
	byID := map[string]model.SuggestedChange{}
	for _, c := range res.Changes {
		byID[c.TaskID] = c
	}
	if byID["B"].SuggestedDate != "2026-12-08" {
		t.Errorf("B suggested = %s, want 2026-12-08", byID["B"].SuggestedDate)
	}
	if byID["C"].SuggestedDate != "2026-12-08" {
		t.Errorf("C suggested = %s, want 2026-12-08", byID["C"].SuggestedDate)
	}
	if !byID["C"].CrossWeek {
		t.Errorf("C move 12-03 -> 12-05 must be flagged cross-week")
	}
}

func TestPreviewRespectsLockedTask(t *testing.T) {
	locked := mkTask("B", "2026-12-02", "A")
	locked.LockedDate = "2026-12-02"
	c := mkTask("C", "2026-12-03", "B")
	tasks := []*model.Task{mkTask("A", "2026-12-01"), locked, c}

	res, err := New().Preview(tasks, "A", "2026-12-08")
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if len(res.Blocked) != 1 || res.Blocked[0].TaskID != "B" {
		t.Fatalf("want B blocked, got %+v", res.Blocked)
	}
	// C is downstream of a locked B: B keeps 12-02, so C has no violation.
	if len(res.Changes) != 0 {
		t.Fatalf("locked node must stop propagation, got changes %+v", res.Changes)
	}
}

func TestPreviewNoChangeWhenEarliestStillSatisfied(t *testing.T) {
	tasks := []*model.Task{
		mkTask("A", "2026-12-01"),
		mkTask("B", "2026-12-10", "A"),
	}
	res, err := New().Preview(tasks, "A", "2026-12-03")
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if len(res.Changes) != 0 || len(res.Blocked) != 0 {
		t.Fatalf("expected no suggestions, got %+v", res)
	}
}

func TestPreviewDiamondTakesMaxDate(t *testing.T) {
	tasks := []*model.Task{
		mkTask("A", "2026-12-01"),
		mkTask("B", "2026-12-02", "A"),
		mkTask("C", "2026-12-02", "A"),
		mkTask("D", "2026-12-03", "B", "C"),
	}
	res, err := New().Preview(tasks, "A", "2026-12-07")
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	var d *model.SuggestedChange
	for i := range res.Changes {
		if res.Changes[i].TaskID == "D" {
			d = &res.Changes[i]
		}
	}
	if d == nil {
		t.Fatalf("D missing from changes: %+v", res.Changes)
	}
	if d.SuggestedDate != "2026-12-07" {
		t.Errorf("D = %s, want max of predecessors 2026-12-07", d.SuggestedDate)
	}
}

func TestScanFindsViolationAndMovedTask(t *testing.T) {
	moved := mkTask("B", "2026-12-09", "A")
	moved.OriginalDate = "2026-12-02" // cross-week move, original retained
	tasks := []*model.Task{
		mkTask("A", "2026-12-08"),
		moved,
	}
	warnings := New().Scan(tasks)
	if len(warnings) != 1 {
		t.Fatalf("want 1 warning, got %+v", warnings)
	}
	w := warnings[0]
	if w.TaskID != "B" || !w.CrossWeek || !w.Moved {
		t.Errorf("unexpected warning: %+v", w)
	}
	if w.EarliestDate != "2026-12-08" {
		t.Errorf("earliest = %s, want 2026-12-08", w.EarliestDate)
	}
}

func TestExportDepsFlattensEdges(t *testing.T) {
	tasks := []*model.Task{
		mkTask("A", "2026-12-01"),
		mkTask("B", "2026-12-02", "A"),
		mkTask("C", "2026-12-03", "B"),
	}
	edges := New().ExportDeps(tasks)
	if len(edges) != 2 {
		t.Fatalf("want 2 edges, got %d", len(edges))
	}
	if edges[0].FromID != "A" || edges[0].ToID != "B" {
		t.Errorf("edge 0 = %+v", edges[0])
	}
}

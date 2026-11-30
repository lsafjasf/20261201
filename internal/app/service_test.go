package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func testSeed(t *testing.T) Seed {
	t.Helper()
	seed, err := LoadSeed(filepath.Join("..", "..", "data", "documents.json"))
	if err != nil {
		t.Fatal(err)
	}
	return seed
}

func testService(t *testing.T) (*Service, string) {
	t.Helper()
	statePath := filepath.Join(t.TempDir(), "state.json")
	now := func() time.Time {
		return time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC)
	}
	service, err := openService(testSeed(t), statePath, now)
	if err != nil {
		t.Fatal(err)
	}
	return service, statePath
}

func TestParserPreservesCrossPageAndMergedCoordinates(t *testing.T) {
	service, _ := testService(t)
	bootstrap := service.Bootstrap()
	if len(bootstrap.Documents) != 1 || len(bootstrap.Documents[0].Pages) != 2 {
		t.Fatalf("unexpected documents: %#v", bootstrap.Documents)
	}
	if len(bootstrap.Tables) != 1 {
		t.Fatalf("expected one table, got %d", len(bootstrap.Tables))
	}
	table := bootstrap.Tables[0]
	if table.HeaderRows != 2 || table.ParseRun != 1 {
		t.Fatalf("unexpected table metadata: %#v", table)
	}
	if len(table.HeaderOccurrences) != 2 {
		t.Fatalf("expected two header occurrences, got %d", len(table.HeaderOccurrences))
	}
	if len(table.Merges) != 5 {
		t.Fatalf("expected five merged ranges, got %d", len(table.Merges))
	}

	header, err := service.Source(table.ID, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(header.Locations) != 2 {
		t.Fatalf("expected primary and continuation header sources, got %d", len(header.Locations))
	}
	if header.Locations[0].Kind != "merged-header" {
		t.Errorf("unexpected primary kind: %s", header.Locations[0].Kind)
	}
	if header.Locations[1].Kind != "merged-header-continuation" {
		t.Errorf("unexpected continuation kind: %s", header.Locations[1].Kind)
	}
	if header.Locations[0].Page != 1 || header.Locations[1].Page != 2 {
		t.Errorf("header pages not separated: %#v", header.Locations)
	}

	covered, err := service.Source(table.ID, 6, 3)
	if err != nil {
		t.Fatal(err)
	}
	if covered.Cell.Row != 6 || covered.Cell.Col != 2 {
		t.Fatalf("covered coordinate did not resolve to merge anchor: %#v", covered.Cell)
	}
	if covered.Merge == nil || covered.Merge.ColSpan != 2 {
		t.Fatalf("expected merged data range, got %#v", covered.Merge)
	}
	if covered.Locations[0].Kind != "merged-cell" || covered.Locations[0].Page != 2 {
		t.Errorf("unexpected merged source: %#v", covered.Locations)
	}
}

func TestPendingCellsAreExposedInQueue(t *testing.T) {
	service, _ := testService(t)
	if stats := service.Bootstrap().Stats; stats.Pending != 2 || stats.Confirmed != 0 {
		t.Fatalf("unexpected stats: %#v", stats)
	}
	lookup, err := service.Source("tbl-batch-results", 3, 3)
	if err != nil {
		t.Fatal(err)
	}
	if lookup.Cell.Status != "pending" || lookup.Cell.Issue == "" {
		t.Fatalf("empty cell should require review: %#v", lookup.Cell)
	}
}

func TestConfirmedCorrectionSurvivesReparseAndReload(t *testing.T) {
	service, statePath := testService(t)
	result, err := service.UpdateCell("tbl-batch-results", 3, 3, CorrectionInput{
		Value: "99.8",
		Note:  "依据原始记录补录",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Cell.Status != "confirmed" || result.Cell.Value != "99.8" {
		t.Fatalf("correction was not applied: %#v", result.Cell)
	}
	if result.Cell.RawValue != "" {
		t.Fatalf("raw parser value should be retained, got %q", result.Cell.RawValue)
	}

	reparsed, err := service.ReparseTable("tbl-batch-results")
	if err != nil {
		t.Fatal(err)
	}
	if reparsed.PreservedFixes != 1 || reparsed.Table.ParseRun != 2 {
		t.Fatalf("unexpected reparse result: %#v", reparsed)
	}
	cell, ok := cellAt(&reparsed.Table, 3, 3)
	if !ok || cell.Value != "99.8" || cell.Status != "confirmed" || cell.CorrectionID == "" {
		t.Fatalf("confirmed correction was overwritten: %#v", cell)
	}
	if len(reparsed.Table.Merges) != 5 {
		t.Fatalf("merged ranges changed during reparse: %d", len(reparsed.Table.Merges))
	}
	lookup, err := service.Source("tbl-batch-results", 3, 3)
	if err != nil {
		t.Fatal(err)
	}
	if lookup.Cell.Value != "99.8" || len(lookup.Locations) != 1 || lookup.Locations[0].Page != 1 {
		t.Fatalf("corrected cell lost source trace: %#v", lookup)
	}

	data, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}
	var saved State
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if len(saved.Corrections) != 1 {
		t.Fatalf("expected one durable correction, got %d", len(saved.Corrections))
	}

	reloaded, err := openService(testSeed(t), statePath, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	table, err := reloaded.Table("tbl-batch-results")
	if err != nil {
		t.Fatal(err)
	}
	cell, ok = cellAt(&table, 3, 3)
	if !ok || cell.Value != "99.8" || cell.Status != "confirmed" {
		t.Fatalf("correction did not survive reload: %#v", cell)
	}
}

func TestReparseRetainsCorrectionWhenCoordinateDisappears(t *testing.T) {
	table := Table{
		ID:       "tbl-test",
		RowCount: 1,
		ColCount: 1,
		Cells: []Cell{{
			ID:      "tbl-test:r0c0",
			Row:     0,
			Col:     0,
			RowSpan: 1,
			ColSpan: 1,
			Value:   "解析值",
			Status:  "ok",
		}},
	}
	applied := applyCorrectionsToTable(&table, []Correction{{
		ID:      "fix-0001",
		TableID: "tbl-test",
		Row:     4,
		Col:     2,
		Value:   "人工值",
	}})
	if applied != 1 || table.RowCount != 5 || table.ColCount != 3 {
		t.Fatalf("missing correction was not retained: %#v", table)
	}
	cell, ok := cellAt(&table, 4, 2)
	if !ok || cell.Value != "人工值" || cell.Status != "confirmed" || cell.Issue == "" {
		t.Fatalf("retained cell is incomplete: %#v", cell)
	}
}

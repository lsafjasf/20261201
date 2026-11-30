package path

import (
	"testing"

	"learningpath/internal/domain"
)

func mat(id string, prereqs ...string) domain.Material {
	return domain.Material{ID: id, Status: domain.StatusOnline, Prerequisites: prereqs}
}

func TestAnalyzeTopoOrderStable(t *testing.T) {
	mats := map[string]domain.Material{
		"a": mat("a"),
		"b": mat("b", "a"),
		"c": mat("c", "a"),
		"d": mat("d", "b", "c"),
	}
	// input deliberately shuffled; ties (b vs c) keep original relative order,
	// and c appears before b in the input, so c is emitted first.
	got := Analyze(mats, []string{"d", "c", "b", "a"})
	if got.Conflict {
		t.Fatalf("unexpected conflict: %+v", got.Issues)
	}
	want := []string{"a", "c", "b", "d"}
	if len(got.OrderedIDs) != len(want) {
		t.Fatalf("got %v want %v", got.OrderedIDs, want)
	}
	for i := range want {
		if got.OrderedIDs[i] != want[i] {
			t.Fatalf("got %v want %v", got.OrderedIDs, want)
		}
	}
}

func TestAnalyzeMissingPrereqRetainsOriginal(t *testing.T) {
	mats := map[string]domain.Material{
		"a": mat("a", "ghost"),
		"b": mat("b"),
	}
	original := []string{"a", "b"}
	got := Analyze(mats, original)
	if !got.Conflict {
		t.Fatal("expected conflict for missing prerequisite")
	}
	if len(got.OrderedIDs) != 2 || got.OrderedIDs[0] != "a" || got.OrderedIDs[1] != "b" {
		t.Fatalf("original order must be retained, got %v", got.OrderedIDs)
	}
	found := false
	for _, is := range got.Issues {
		if is.Kind == domain.KindMissingPrereq && is.Severity == domain.SeverityError {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing prerequisite issue not reported: %+v", got.Issues)
	}
}

func TestAnalyzeCycleRetainsOriginal(t *testing.T) {
	mats := map[string]domain.Material{
		"a": mat("a", "b"),
		"b": mat("b", "a"),
		"c": mat("c"),
	}
	original := []string{"a", "b", "c"}
	got := Analyze(mats, original)
	if !got.Conflict {
		t.Fatal("expected conflict for cycle")
	}
	if got.OrderedIDs[0] != "a" || got.OrderedIDs[2] != "c" {
		t.Fatalf("original order must be retained, got %v", got.OrderedIDs)
	}
	hasCycle := false
	for _, is := range got.Issues {
		if is.Kind == domain.KindCycle {
			hasCycle = true
		}
	}
	if !hasCycle {
		t.Fatalf("cycle issue not reported: %+v", got.Issues)
	}
}

func TestAnalyzeVersionReplacement(t *testing.T) {
	mats := map[string]domain.Material{
		"v1": {ID: "v1", Status: domain.StatusOffline, ReplacementID: "v2"},
		"v2": {ID: "v2", Status: domain.StatusOnline, Replaces: "v1"},
		"x":  mat("x", "v2"),
	}
	got := Analyze(mats, []string{"x", "v1"})
	if got.Conflict {
		t.Fatalf("replacement should not conflict: %+v", got.Issues)
	}
	if got.Effective["v1"] != "v2" {
		t.Fatalf("v1 should resolve to v2, got %q", got.Effective["v1"])
	}
	// v2 must precede x in the ordered result
	order := map[string]int{}
	for i, id := range got.OrderedIDs {
		order[id] = i
	}
	if order["v2"] >= order["x"] {
		t.Fatalf("replaced prerequisite must be ordered first: %v", got.OrderedIDs)
	}
	hasReplacedOrOffline := false
	for _, is := range got.Issues {
		if is.Kind == domain.KindOffline || is.Kind == domain.KindReplaced {
			hasReplacedOrOffline = true
		}
	}
	if !hasReplacedOrOffline {
		t.Fatalf("replacement notice missing: %+v", got.Issues)
	}
}

func TestAnalyzeDeduplicatesCollapsedVersions(t *testing.T) {
	mats := map[string]domain.Material{
		"v1": {ID: "v1", Status: domain.StatusOffline, ReplacementID: "v2"},
		"v2": {ID: "v2", Status: domain.StatusOnline, Replaces: "v1"},
	}
	got := Analyze(mats, []string{"v1", "v2"})
	if len(got.OrderedIDs) != 1 {
		t.Fatalf("collapsed versions should yield one node, got %v", got.OrderedIDs)
	}
}

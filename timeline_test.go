package main

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

func at(day int) time.Time {
	return time.Date(2026, 11, day, 10, 0, 0, 0, time.UTC)
}

func req(key, channel string, day int) IngestRequest {
	return IngestRequest{
		DedupKey:   key,
		CustomerID: "cust-t",
		Type:       "email",
		Stage:      "active",
		Title:      "t-" + key,
		EventTime:  at(day),
		Channel:    channel,
		Status:     "confirmed",
	}
}

func keyForDay(day int) string {
	return fmt.Sprintf("k%02d", day)
}

func TestOutOfOrderAndDuplicateIngest(t *testing.T) {
	s, err := openStore(filepath.Join(t.TempDir(), "events.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, day := range []int{10, 2, 5} {
		if _, err := s.ingest(req(keyForDay(day), "email", day)); err != nil {
			t.Fatal(err)
		}
	}
	res, err := s.ingest(req(keyForDay(5), "call", 5))
	if err != nil {
		t.Fatal(err)
	}
	if !res.Merged {
		t.Fatal("expected duplicate report to merge")
	}

	tl := s.timeline("cust-t")
	if len(tl.Events) != 3 {
		t.Fatalf("expected 3 events after dedup, got %d", len(tl.Events))
	}
	for i, wantDay := range []int{2, 5, 10} {
		if got := tl.Events[i].EventTime.Day(); got != wantDay {
			t.Fatalf("position %d: expected day %d, got %d (arrival order leaked)", i, wantDay, got)
		}
	}
	merged := tl.Events[1]
	if len(merged.Channels) != 2 || merged.Channels[0] != "call" || merged.Channels[1] != "email" {
		t.Fatalf("expected merged channels [call email], got %v", merged.Channels)
	}
	if tl.Range.Min == nil || tl.Range.Min.Day() != 2 || tl.Range.Max.Day() != 10 {
		t.Fatalf("unexpected range: %+v", tl.Range)
	}
}

func TestSummaryOnlyUsesConfirmedEvents(t *testing.T) {
	s, err := openStore(filepath.Join(t.TempDir(), "events.json"))
	if err != nil {
		t.Fatal(err)
	}
	pending := req("p1", "email", 3)
	pending.Status = "pending"
	if _, err := s.ingest(pending); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ingest(req("c1", "ticket", 4)); err != nil {
		t.Fatal(err)
	}

	tl := s.timeline("cust-t")
	stages := MockSummarizer{}.Summarize("cust-t", tl.Events)
	if len(stages) != 1 || stages[0].Count != 1 {
		t.Fatalf("expected 1 stage with 1 confirmed event, got %+v", stages)
	}
	pendingID := tl.Events[0].ID
	for _, src := range stages[0].Sources {
		if src == pendingID {
			t.Fatalf("pending event %s leaked into summary sources", src)
		}
	}
}

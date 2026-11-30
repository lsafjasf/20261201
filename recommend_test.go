package main

import (
	"testing"
	"time"
)

func setup(t *testing.T) (*Recommender, []Document) {
	t.Helper()
	rec := NewRecommender(NewMockModel())
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.Local)
	rec.now = func() time.Time { return now }
	return rec, seedDocs(now)
}

func find(recs []Recommendation, id string) *Recommendation {
	for i := range recs {
		if recs[i].Doc.ID == id {
			return &recs[i]
		}
	}
	return nil
}

func TestReadAndNearDuplicateExcluded(t *testing.T) {
	rec, docs := setup(t)
	// d01 已读，d04 是 d01 的近重复转载，两者都不应出现。
	recs := rec.Recommend(docs, []string{"d01"}, nil, 10)
	if find(recs, "d01") != nil {
		t.Fatal("read document should be excluded")
	}
	if find(recs, "d04") != nil {
		t.Fatal("near-duplicate of a read document should be excluded")
	}
}

func TestFeedbackExclusionAndPin(t *testing.T) {
	rec, docs := setup(t)
	fb := map[string]Feedback{
		"d02": {Ignored: true},
		"d03": {Irrelevant: true},
		"d24": {Pinned: true},
	}
	recs := rec.Recommend(docs, []string{"d01"}, fb, 10)
	if find(recs, "d02") != nil {
		t.Fatal("ignored document should be excluded")
	}
	if find(recs, "d03") != nil {
		t.Fatal("irrelevant document should be excluded")
	}
	pinned := find(recs, "d24")
	if pinned == nil || !pinned.Pinned {
		t.Fatal("pinned document should be present and marked")
	}
	if recs[0].Doc.ID != "d24" {
		t.Fatal("pinned document should be first")
	}
}

func TestTopicConcentrationCapped(t *testing.T) {
	rec, docs := setup(t)
	recs := rec.Recommend(docs, []string{"d01"}, nil, 10)
	count := map[string]int{}
	for _, r := range recs {
		count[r.Doc.Topic]++
		if count[r.Doc.Topic] > topicMaxPerList {
			t.Fatalf("topic %q appears %d times, exceeds cap", r.Doc.Topic, count[r.Doc.Topic])
		}
	}
}

func TestHitPassageAndDiffPresent(t *testing.T) {
	rec, docs := setup(t)
	recs := rec.Recommend(docs, []string{"d01"}, nil, 5)
	if len(recs) == 0 {
		t.Fatal("expected recommendations")
	}
	for _, r := range recs {
		if r.HitPassage == "" {
			t.Fatalf("%s: hit passage empty", r.Doc.ID)
		}
		if r.Diff == "" {
			t.Fatalf("%s: diff empty", r.Doc.ID)
		}
	}
}

func TestFreshnessAffectsScore(t *testing.T) {
	rec, docs := setup(t)
	now := rec.now()
	var fresh, stale Document
	for _, d := range docs {
		if d.ID == "d05" { // 1 天前
			fresh = d
		}
		if d.ID == "d08" { // 30 天前
			stale = d
		}
	}
	f, s := freshness(fresh.PublishedAt, now), freshness(stale.PublishedAt, now)
	if f <= s {
		t.Fatalf("newer doc freshness %v should exceed older %v", f, s)
	}
	if s >= 1 {
		t.Fatalf("stale doc freshness should decay below 1, got %v", s)
	}
}

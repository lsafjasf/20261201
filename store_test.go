package main

import "testing"

func newTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func findVariant(s *Store, docID, kind string) *Variant {
	for _, v := range s.ListVariants(docID) {
		if v.Kind == kind {
			return v
		}
	}
	return nil
}

func TestSourceUpdateMarksVariantsStale(t *testing.T) {
	s := newTestStore(t)
	d := s.CreateDocument("t", "增长35%。包含3项功能。")
	if _, ok := s.GenerateVariants(d.ID); !ok {
		t.Fatal("generate failed")
	}
	for _, v := range s.ListVariants(d.ID) {
		if v.Stale {
			t.Fatalf("%s should be fresh after generate", v.Kind)
		}
	}
	s.UpdateDocument(d.ID, "t", "增长42%。包含3项功能。")
	for _, v := range s.ListVariants(d.ID) {
		if !v.Stale {
			t.Fatalf("%s should be stale after source update", v.Kind)
		}
	}
}

func TestVariantEditClearsStaleWhenFactsMatch(t *testing.T) {
	s := newTestStore(t)
	d := s.CreateDocument("t", "增长35%。")
	s.GenerateVariants(d.ID)
	s.UpdateDocument(d.ID, "t", "增长42%。")
	sum := findVariant(s, d.ID, KindSummary)
	if _, ok := s.UpdateVariant(sum.ID, "增长42%。"); !ok {
		t.Fatal("update failed")
	}
	if got := findVariant(s, d.ID, KindSummary); got.Stale {
		t.Fatalf("summary should be fresh, reason: %s", got.StaleReason)
	}
	// Other variants remain stale and untouched.
	if got := findVariant(s, d.ID, KindSocial); !got.Stale {
		t.Fatal("social should still be stale")
	}
}

func TestRollbackCreatesLinkedVersionAndRechecksFacts(t *testing.T) {
	s := newTestStore(t)
	d := s.CreateDocument("t", "增长35%。")
	s.GenerateVariants(d.ID)
	sum := findVariant(s, d.ID, KindSummary)
	s.UpdateVariant(sum.ID, "人工改写,没有事实数字。")
	vers := s.ListVersions(sum.ID)
	if len(vers) != 2 {
		t.Fatalf("want 2 versions, got %d", len(vers))
	}
	v, ver, ok := s.RollbackVariant(sum.ID, vers[0].ID)
	if !ok {
		t.Fatal("rollback failed")
	}
	if ver.Number != 3 || ver.Content != vers[0].Content {
		t.Fatalf("rollback should append v3 with v1 content, got %+v", ver)
	}
	if v.Stale {
		t.Fatalf("v1 content contains the facts, should be fresh: %s", v.StaleReason)
	}
}

func TestDeleteVariantLeavesSourceAndSiblings(t *testing.T) {
	s := newTestStore(t)
	d := s.CreateDocument("t", "增长35%。")
	s.GenerateVariants(d.ID)
	soc := findVariant(s, d.ID, KindSocial)
	if !s.DeleteVariant(soc.ID) {
		t.Fatal("delete failed")
	}
	if _, ok := s.GetDocument(d.ID); !ok {
		t.Fatal("source must survive variant deletion")
	}
	if findVariant(s, d.ID, KindSummary) == nil || findVariant(s, d.ID, KindEmail) == nil {
		t.Fatal("sibling variants must survive")
	}
	if findVariant(s, d.ID, KindSocial) != nil {
		t.Fatal("deleted variant should be gone")
	}
}

func TestMissingFacts(t *testing.T) {
	facts := ExtractFacts("我们于2026-01-15发布。增长35%。")
	for _, want := range []string{"2026-01-15", "35%"} {
		found := false
		for _, f := range facts {
			if f == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("fact %q not extracted from %v", want, facts)
		}
	}
	if m := MissingFacts(facts, "增长35%。"); len(m) == 0 {
		t.Fatal("should report missing date fact")
	}
}

package store_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"faqcluster/internal/model"
	"faqcluster/internal/store"
)

func TestMutateFailureLeavesFileUntouched(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	boom := errors.New("boom")
	if err := st.Mutate("import", "should fail", func(s *model.State) error {
		s.Groups["g1"] = &model.Group{ID: "g1", Name: "x", Kind: model.KindCandidate}
		return boom
	}); !errors.Is(err, boom) {
		t.Fatalf("expected boom, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "state.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("state.json must not exist after a failed first mutation")
	}

	// A successful mutation writes state.json; a later failure must not alter it.
	if err := st.Mutate("import", "ok", func(s *model.State) error {
		s.Groups["g1"] = &model.Group{ID: "g1", Name: "x", Kind: model.KindCandidate}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Mutate("import", "fail again", func(s *model.State) error {
		delete(s.Groups, "g1")
		return boom
	}); !errors.Is(err, boom) {
		t.Fatalf("expected boom, got %v", err)
	}
	after, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("state.json changed after failed mutation")
	}
	if _, err := os.Stat(filepath.Join(dir, "history", "v1.json")); err != nil {
		t.Fatal("snapshot v1.json missing")
	}
}

func TestRollbackToUnknownVersion(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Rollback(42); !errors.Is(err, store.ErrVersionNotFound) {
		t.Fatalf("expected ErrVersionNotFound, got %v", err)
	}
}

func TestReopenLoadsPersistedState(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Mutate("rename", "x", func(s *model.State) error {
		s.Groups["g1"] = &model.Group{ID: "g1", Name: "持久化", Kind: model.KindTopic, NameManual: true}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	st2, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := st2.View().Groups["g1"].Name; got != "持久化" {
		t.Fatalf("state not persisted, got %q", got)
	}
	if n := len(st2.History()); n != 1 {
		t.Fatalf("history not persisted, got %d entries", n)
	}
}

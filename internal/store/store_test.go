package store

import (
	"errors"
	"path/filepath"
	"testing"

	"inbox/internal/model"
)

func TestMutatePersistsAndReloads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")

	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	err = st.Mutate(func(state *model.State) error {
		state.Documents["DOC-000001"] = &model.Document{
			ID: "DOC-000001", Name: "a.txt", Status: "inbox",
		}
		state.NextDocSeq = 2
		state.NextBatchSeq = 4
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	reloaded, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	snap := reloaded.Snapshot()
	if snap.NextBatchSeq != 4 || snap.NextDocSeq != 2 {
		t.Fatalf("sequences not persisted: %+v", snap)
	}
	if snap.Documents["DOC-000001"].Name != "a.txt" {
		t.Fatal("document not persisted")
	}
}

func TestMutateRollbackOnError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}

	boom := st.Mutate(func(state *model.State) error {
		state.NextDocSeq = 99
		return errors.New("boom")
	})
	if boom == nil {
		t.Fatal("expected mutation error")
	}
	if got := st.Snapshot().NextDocSeq; got != 1 {
		t.Fatalf("failed mutation must not change state, got seq=%d", got)
	}
}

package notes

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStoreLifecycle(t *testing.T) {
	dir := t.TempDir()
	store, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	first, err := store.Add(Note{SessionID: "s1", RowID: 1, Type: "added", Title: "新增段落", Content: "需要补充示例"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.Add(Note{SessionID: "s2", RowID: 2, Content: "另一个会话"})
	if err != nil {
		t.Fatal(err)
	}
	if first.ID == "" || first.CreatedAt.IsZero() {
		t.Fatalf("persisted note missing metadata: %+v", first)
	}

	sessionNotes, err := store.List("s1")
	if err != nil || len(sessionNotes) != 1 || sessionNotes[0].ID != first.ID {
		t.Fatalf("session filter failed: %+v err=%v", sessionNotes, err)
	}
	all, err := store.List("")
	if err != nil || len(all) != 2 {
		t.Fatalf("expected 2 notes, got %d (err=%v)", len(all), err)
	}

	found, err := store.Delete(second.ID)
	if err != nil || !found {
		t.Fatalf("delete failed: found=%v err=%v", found, err)
	}
	missing, err := store.Delete(second.ID)
	if err != nil || missing {
		t.Fatalf("second delete should report not found: %v %v", missing, err)
	}

	reloaded, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	items, err := reloaded.List("")
	if err != nil || len(items) != 1 || items[0].ID != first.ID {
		t.Fatalf("file did not persist correctly: %+v", items)
	}

	data, err := os.ReadFile(filepath.Join(dir, "notes.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(dir) || len(data) == 0 {
		t.Fatal("notes file should contain persisted JSON")
	}
}

func TestStoreRejectsEmptyContent(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Add(Note{Content: "  "}); err == nil {
		t.Fatal("expected empty content to be rejected")
	}
}

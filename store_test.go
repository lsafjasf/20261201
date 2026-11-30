package main

import (
	"path/filepath"
	"testing"
)

func TestStorePersistsDraftHistoryAndVersions(t *testing.T) {
	storePath := filepath.Join(t.TempDir(), "store.json")
	store, err := OpenStore(storePath)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}

	created, err := store.Create("测试长文", testSource)
	if err != nil {
		t.Fatalf("create article: %v", err)
	}
	if len(created.Versions) != 1 {
		t.Fatalf("expected initial version, got %d", len(created.Versions))
	}
	if len(created.History) != 1 || created.History[0].Action != "generate" {
		t.Fatalf("expected generation history, got %#v", created.History)
	}

	outline := cloneNodes(created.Draft.Outline)
	oldTitle := outline[0].Title
	outline[0].Title = "重新命名的章节"
	updated, err := store.UpdateDraft(
		created.ID,
		"测试长文（修订）",
		outline,
		"title",
		"修改章节标题",
	)
	if err != nil {
		t.Fatalf("update draft: %v", err)
	}
	if !updated.Dirty {
		t.Fatal("draft update should mark article dirty")
	}
	if updated.History[0].Label != "修改标题" {
		t.Fatalf("unexpected history label: %q", updated.History[0].Label)
	}
	if updated.Draft.Outline[0].Title == oldTitle {
		t.Fatal("draft title did not change")
	}

	saved, err := store.SaveVersion(created.ID, updated.Draft.Title, "完成结构调整", updated.Draft.Outline)
	if err != nil {
		t.Fatalf("save version: %v", err)
	}
	if len(saved.Versions) != 2 {
		t.Fatalf("expected two versions, got %d", len(saved.Versions))
	}
	if saved.Versions[1].Number != 2 || saved.Dirty {
		t.Fatalf("unexpected saved version state: %#v", saved.Versions[1])
	}
	if saved.History[0].Action != "save" {
		t.Fatalf("expected save history first, got %#v", saved.History[0])
	}

	reopened, err := OpenStore(storePath)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	persisted, err := reopened.Get(created.ID)
	if err != nil {
		t.Fatalf("get persisted article: %v", err)
	}
	if len(persisted.Versions) != 2 || persisted.Draft.Title != "测试长文（修订）" {
		t.Fatalf("persisted article mismatch: %#v", persisted)
	}
}

func TestValidateDraftRejectsFourthLevel(t *testing.T) {
	draft := generateMockDraft(testSource, "测试")
	draft.Outline[0].Children[0].Children[0].Children = []Node{{
		ID:        "too_deep",
		Title:     "第四级",
		CorePoint: "不应被允许",
	}}
	if err := validateDraft(draft.Title, draft.Outline); err == nil {
		t.Fatal("expected validation error for a fourth level")
	}
}

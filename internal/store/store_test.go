package store

import (
	"path/filepath"
	"testing"
)

func TestDraftStaleLifecycleAndAdoption(t *testing.T) {
	data, err := Open(filepath.Join(t.TempDir(), "store.json"))
	if err != nil {
		t.Fatal(err)
	}
	snapshot := data.Snapshot()

	first, err := data.SaveDraft(DraftUpdate{
		To:      snapshot.Draft.To,
		Cc:      snapshot.Draft.Cc,
		Body:    "更新后的预算正文",
		Subject: "Q4 市场预算方案确认",
	})
	if err != nil {
		t.Fatal(err)
	}
	if first.SubjectStale {
		t.Fatal("new subject should not be stale")
	}

	second, err := data.SaveDraft(DraftUpdate{
		To:      snapshot.Draft.To,
		Cc:      snapshot.Draft.Cc,
		Body:    "再次修改后的预算正文",
		Subject: "Q4 市场预算方案确认",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !second.SubjectStale {
		t.Fatal("subject should be stale after body change")
	}

	third, err := data.SaveDraft(DraftUpdate{
		To:      snapshot.Draft.To,
		Cc:      snapshot.Draft.Cc,
		Body:    second.Body,
		Subject: "Q4 市场预算方案最终确认",
	})
	if err != nil {
		t.Fatal(err)
	}
	if third.SubjectStale {
		t.Fatal("editing the subject should clear stale state")
	}

	draft, entry, err := data.Adopt(AdoptRequest{
		Subject: "Q4 市场预算方案最终确认",
		Body:    third.Body,
		To:      third.To,
		Cc:      third.Cc,
		Sources: []string{"body", "history"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if draft.Subject != "Q4 市场预算方案最终确认" || draft.SubjectStale {
		t.Fatalf("unexpected adopted draft: %#v", draft)
	}
	if entry.ID == "" || entry.AdoptedCount < 1 {
		t.Fatalf("unexpected history entry: %#v", entry)
	}
}

func TestHistorySearchAndIDOrder(t *testing.T) {
	data, err := Open(filepath.Join(t.TempDir(), "store.json"))
	if err != nil {
		t.Fatal(err)
	}
	results := data.History("李娜")
	if len(results) == 0 {
		t.Fatal("expected recipient search results")
	}
	items := data.HistoryByIDs([]string{"h-0004", "h-0001"})
	if len(items) != 2 || items[0].ID != "h-0004" || items[1].ID != "h-0001" {
		t.Fatalf("IDs were not preserved: %#v", items)
	}
}

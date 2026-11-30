package model

import (
	"context"
	"testing"
)

func TestMockSummarizeDeterministic(t *testing.T) {
	client := NewMock()
	req := Request{
		OldName: "old.md",
		NewName: "new.md",
		Changes: []Change{
			{RowID: 1, Type: Added, NewPreview: "新增的段落内容"},
			{RowID: 2, Type: Removed, OldPreview: "删除的段落内容"},
			{RowID: 3, Type: Modified, OldPreview: "旧描述", NewPreview: "新描述", Similarity: 0.6},
			{RowID: 4, Type: "unchanged"},
		},
	}

	first, err := client.Summarize(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	second, err := client.Summarize(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 3 {
		t.Fatalf("expected 3 summaries, got %d", len(first))
	}
	for i := range first {
		if first[i] != second[i] {
			t.Fatalf("mock output is not deterministic: %+v vs %+v", first[i], second[i])
		}
		if first[i].Model != MockName {
			t.Fatalf("unexpected model name %q", first[i].Model)
		}
	}
	if first[2].Title != "语义修改" || first[0].Title != "新增段落" || first[1].Title != "删除段落" {
		t.Fatalf("unexpected titles: %+v", first)
	}
}

func TestMockClipsLongPreview(t *testing.T) {
	got := clip(string(make([]rune, 80)))
	if len([]rune(got)) != 41 {
		t.Fatalf("expected clip to 40 runes plus ellipsis, got %d", len([]rune(got)))
	}
	if clip("") != "（空段落）" {
		t.Fatalf("empty preview should have fallback text, got %q", clip(""))
	}
}

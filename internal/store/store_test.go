package store

import (
	"testing"
)

func TestJSONPersistence(t *testing.T) {
	dir := t.TempDir()
	storage, err := New(dir)
	if err != nil {
		t.Fatalf("打开存储失败: %v", err)
	}

	doc := &Document{
		ID:      "doc_1",
		Title:   "测试制度",
		Content: "第一条 测试内容。",
		Clauses: []Clause{{Number: "第一条", Index: 0, Text: "第一条 测试内容。"}},
	}
	if err := storage.SaveDocument(doc); err != nil {
		t.Fatalf("保存文档失败: %v", err)
	}

	reopened, err := New(dir)
	if err != nil {
		t.Fatalf("重新打开存储失败: %v", err)
	}
	got, err := reopened.GetDocument("doc_1")
	if err != nil {
		t.Fatalf("读取文档失败: %v", err)
	}
	if got.Title != "测试制度" || len(got.Clauses) != 1 || got.Clauses[0].Number != "第一条" {
		t.Fatalf("持久化数据不一致: %+v", got)
	}

	if _, err := reopened.GetDocument("not-exist"); err != ErrNotFound {
		t.Fatalf("期望 ErrNotFound，实际 %v", err)
	}

	cmp := &Comparison{
		ID:       "cmp_1",
		OldTitle: "旧版",
		NewTitle: "新版",
		Stats:    Stats{Same: 1, Added: 2},
	}
	if err := reopened.SaveComparison(cmp); err != nil {
		t.Fatalf("保存对照失败: %v", err)
	}
	list, err := reopened.ListComparisons()
	if err != nil || len(list) != 1 || list[0].Stats.Added != 2 {
		t.Fatalf("对照列表异常: %v %+v", err, list)
	}
}

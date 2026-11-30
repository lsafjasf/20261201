package main

import (
	"testing"
	"time"
)

func testDocs() []Document {
	return []Document{
		{ID: "d1", Title: "Go 并发", Author: "张三", Tags: []string{"go", "后端"}, Date: "2026-11-20"},
		{ID: "d2", Title: "前端性能", Author: "李雷", Tags: []string{"前端"}, Date: "2026-10-05"},
		{ID: "d3", Title: "李雷随笔", Author: "王芳", Tags: []string{"李雷"}, Date: "2026-11-28"},
		{ID: "d4", Title: "旧文", Author: "张三", Tags: []string{"go"}, Date: "2025-01-01"},
	}
}

func parse(t *testing.T, q string, clar map[string]string) *ParseResult {
	t.Helper()
	m := &MockModel{Docs: testDocs(), Now: time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local)}
	return m.Parse(q, clar)
}

func TestNestedAndOr(t *testing.T) {
	res := parse(t, "标签为 go 并且 (作者为 张三 或者 作者为 王芳)", nil)
	if res.Blocked {
		t.Fatalf("不应被阻止: %v", res.UnknownFields)
	}
	if res.Tree.Type != "group" || res.Tree.Op != "and" {
		t.Fatalf("顶层应为 and 组: %+v", res.Tree)
	}
	if res.Estimate != 2 { // d1, d4
		t.Fatalf("预计 2 条, 实际 %d", res.Estimate)
	}
}

func TestNegationScope(t *testing.T) {
	res := parse(t, "标签为 go 并且 不 作者为 张三", nil)
	if res.Estimate != 0 { // go 标签全部出自张三
		t.Fatalf("否定作用域错误, 预计 0 条, 实际 %d", res.Estimate)
	}
	neg := res.Tree.Children[1]
	if !neg.Negated || neg.Field != "author" {
		t.Fatalf("否定应只作用于作者条件: %+v", neg)
	}
}

func TestDateConditions(t *testing.T) {
	res := parse(t, "2026年11月1日之后的资料", nil)
	if res.Estimate != 2 { // d1, d3
		t.Fatalf("预计 2 条, 实际 %d", res.Estimate)
	}
	res = parse(t, "最近7天", nil)
	if res.Estimate != 1 { // d3: 2026-11-28
		t.Fatalf("最近7天预计 1 条, 实际 %d", res.Estimate)
	}
}

func TestRecentAmbiguity(t *testing.T) {
	res := parse(t, "最近的资料", nil)
	if len(res.Ambiguities) != 1 || res.Ambiguities[0].Kind != "recent_days" {
		t.Fatalf("应产生“最近”歧义: %+v", res.Ambiguities)
	}
	id := res.Ambiguities[0].ID
	res = parse(t, "最近的资料", map[string]string{id: "30"})
	if res.Estimate != 2 { // d1 d3
		t.Fatalf("澄清为30天后预计 2 条, 实际 %d", res.Estimate)
	}
}

func TestAuthorTagAmbiguity(t *testing.T) {
	res := parse(t, "李雷", nil)
	if len(res.Ambiguities) != 1 || res.Ambiguities[0].Kind != "field" {
		t.Fatalf("应产生作者/标签歧义: %+v", res.Ambiguities)
	}
	id := res.Ambiguities[0].ID
	if got := parse(t, "李雷", map[string]string{id: "author"}).Estimate; got != 1 {
		t.Fatalf("按作者应命中 1 条, 实际 %d", got)
	}
	if got := parse(t, "李雷", map[string]string{id: "tag"}).Estimate; got != 1 {
		t.Fatalf("按标签应命中 1 条, 实际 %d", got)
	}
}

func TestUnknownFieldBlocks(t *testing.T) {
	res := parse(t, "状态为已读", nil)
	if !res.Blocked || len(res.UnknownFields) == 0 {
		t.Fatalf("未识别字段应阻止应用: %+v", res)
	}
	if _, err := Apply(res.Tree, testDocs()); err == nil {
		t.Fatal("Apply 应拒绝含未识别字段的条件树")
	}
}

func TestSavedFilterRecompute(t *testing.T) {
	dir := t.TempDir()
	st, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	st.AddDocument(Document{ID: "a", Title: "x", Author: "张三", Tags: []string{"go"}, Date: "2026-01-01"})
	f := &SavedFilter{ID: "f1", Name: "go 资料",
		Tree: &Node{Type: "condition", Field: "tag", Op: "contains", Value: "go"}}
	if err := st.SaveFilter(f); err != nil {
		t.Fatal(err)
	}
	if f.LastCount != 1 {
		t.Fatalf("保存时应算得 1 条, 实际 %d", f.LastCount)
	}
	st.AddDocument(Document{ID: "b", Title: "y", Author: "李四", Tags: []string{"go"}, Date: "2026-02-01"})
	got := st.FilterByID("f1")
	if got.LastCount != 2 {
		t.Fatalf("源更新后应重算为 2 条, 实际 %d", got.LastCount)
	}
}

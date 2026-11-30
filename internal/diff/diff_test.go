package diff

import (
	"testing"

	"policy-diff/internal/store"
)

func TestSplitClauses(t *testing.T) {
	content := "制度标题\n\n第一条 总则内容。\n第二条 其他内容。\n一、二级条目内容\n1. 数字编号内容"
	preamble, clauses := SplitClauses(content)

	if preamble != "制度标题" {
		t.Errorf("导语期望 %q，实际 %q", "制度标题", preamble)
	}
	if len(clauses) != 4 {
		t.Fatalf("期望拆出 4 条，实际 %d: %+v", len(clauses), clauses)
	}
	wantNumbers := []string{"第一条", "第二条", "一、", "1."}
	for i, want := range wantNumbers {
		if clauses[i].Number != want {
			t.Errorf("第 %d 条条号期望 %q，实际 %q", i, want, clauses[i].Number)
		}
		if clauses[i].Index != i {
			t.Errorf("第 %d 条顺序下标期望 %d，实际 %d", i, i, clauses[i].Index)
		}
	}

	_, multiLine := SplitClauses("第一条 首行内容\n续行内容并入本条\n第二条 下一条")
	if len(multiLine) != 2 || multiLine[0].Text != "第一条 首行内容\n续行内容并入本条" {
		t.Fatalf("续行未正确并入当前条款: %+v", multiLine)
	}
}

func doc(id, content string) *store.Document {
	preamble, clauses := SplitClauses(content)
	return &store.Document{ID: id, Preamble: preamble, Clauses: clauses}
}

func TestAlignClassifiesAllChangeTypes(t *testing.T) {
	oldDoc := doc("old", "第一条 相同的条款内容。\n第二条 原始表述需要调整。\n第三条 这条将被删除。\n第四条 保持不动的条款。")
	newDoc := doc("new", "第一条 相同的条款内容。\n第二条 修改后的表述内容。\n第四条 保持不动的条款。\n第五条 全新增加的条款。")

	pairs, groups, stats := Align(oldDoc, newDoc)

	if stats.Same != 2 {
		t.Errorf("期望 2 条相同，实际 %d", stats.Same)
	}
	if stats.Modified != 1 {
		t.Errorf("期望 1 条表述变化，实际 %d", stats.Modified)
	}
	if stats.Deleted != 1 {
		t.Errorf("期望 1 条删除，实际 %d", stats.Deleted)
	}
	if stats.Added != 1 {
		t.Errorf("期望 1 条新增，实际 %d", stats.Added)
	}

	var types []store.ChangeType
	for _, pair := range pairs {
		types = append(types, pair.Type)
	}
	wantOrder := []store.ChangeType{
		store.ChangeSame,
		store.ChangeModified,
		store.ChangeDeleted,
		store.ChangeSame,
		store.ChangeAdded,
	}
	if len(types) != len(wantOrder) {
		t.Fatalf("对照序列长度期望 %d，实际 %d", len(wantOrder), len(types))
	}
	for i, want := range wantOrder {
		if types[i] != want {
			t.Errorf("第 %d 个对照类型期望 %s，实际 %s", i, want, types[i])
		}
	}

	if len(groups) != 3 {
		t.Fatalf("表述变化与删除应分成不同组，期望 3 个分组，实际 %d", len(groups))
	}
	for _, pair := range pairs {
		if pair.Type == store.ChangeSame && pair.GroupID != -1 {
			t.Errorf("相同条款不应进入分组，实际 groupId=%d", pair.GroupID)
		}
	}

	modified := pairs[1]
	if len(modified.OldSegs) == 0 || len(modified.NewSegs) == 0 {
		t.Fatal("表述变化条款缺少字符级对照片段")
	}
}

func TestAlignDetectsMovedClause(t *testing.T) {
	oldDoc := doc("old", "第一条 相同锚点条款内容。\n第三条 被重新编号的条款内容完全一致。")
	newDoc := doc("new", "第一条 相同锚点条款内容。\n第二条 全新内容用于打乱匹配路径的条款文本。")

	pairs, _, stats := Align(oldDoc, newDoc)
	if stats.Moved+stats.Deleted == 0 {
		t.Fatalf("未匹配的旧条款应标记为移动或删除，统计: %+v", stats)
	}
	for _, pair := range pairs {
		if pair.Type == store.ChangeMoved && pair.Old == nil {
			t.Fatal("移动条款应保留旧版引用")
		}
	}
}

func TestBuildDeletedDetectsRenumberedMove(t *testing.T) {
	clause := store.Clause{Number: "第三条", Index: 1, Text: "被重新编号的条款内容完全一致。"}
	newTextByText := map[string]store.Clause{
		clause.Text: {Number: "第二条", Index: 1, Text: clause.Text},
	}
	stats := store.Stats{}
	pair := buildDeleted(clause, newTextByText, &stats)
	if pair.Type != store.ChangeMoved {
		t.Fatalf("同文本异条号期望移动，实际 %s", pair.Type)
	}
	if stats.Moved != 1 || stats.Deleted != 0 {
		t.Fatalf("移动统计错误: %+v", stats)
	}

	plainStats := store.Stats{}
	plain := buildDeleted(store.Clause{Number: "第五条", Text: "彻底删除的条款内容。"}, map[string]store.Clause{}, &plainStats)
	if plain.Type != store.ChangeDeleted || plainStats.Deleted != 1 {
		t.Fatalf("未在新文本出现的条款应标记删除: %+v %+v", plain, plainStats)
	}
}

func TestCharSegments(t *testing.T) {
	oldSegs, newSegs := CharSegments("第一条 迟到三十分钟旷工。", "第一条 迟到十五分钟旷工。")

	joinedOld, joinedNew := "", ""
	for _, seg := range oldSegs {
		joinedOld += seg.Text
	}
	for _, seg := range newSegs {
		joinedNew += seg.Text
	}
	if joinedOld != "第一条 迟到三十分钟旷工。" {
		t.Fatalf("旧文本片段拼接不一致: %q", joinedOld)
	}
	if joinedNew != "第一条 迟到十五分钟旷工。" {
		t.Fatalf("新文本片段拼接不一致: %q", joinedNew)
	}

	hasDelete, hasAdd := false, false
	for _, seg := range oldSegs {
		if !seg.Equal && seg.Text == "三" {
			hasDelete = true
		}
	}
	for _, seg := range newSegs {
		if !seg.Equal && seg.Text == "五" {
			hasAdd = true
		}
	}
	if !hasDelete || !hasAdd {
		t.Fatal("字符级片段未标出增删文字")
	}
}

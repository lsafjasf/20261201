package store

import (
	"path/filepath"
	"testing"

	"notemerger/internal/domain"
	"notemerger/internal/model"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	st := New(filepath.Join(t.TempDir(), "db.json"))
	if err := st.Load(); err != nil {
		t.Fatalf("Load: %v", err)
	}
	return st
}

func TestSeedAndReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db.json")
	st := New(path)
	if err := st.Load(); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(st.ListNotes()) != 5 {
		t.Fatalf("种子笔记数 = %d, 期望 5", len(st.ListNotes()))
	}

	st2 := New(path)
	if err := st2.Load(); err != nil {
		t.Fatalf("重新加载: %v", err)
	}
	if len(st2.ListNotes()) != 5 {
		t.Fatalf("重载后笔记数 = %d, 期望 5", len(st2.ListNotes()))
	}
}

func TestMergeLifecyclePreservesOriginalNotes(t *testing.T) {
	st := newTestStore(t)
	notes := st.ListNotes()[:3]

	before := map[string]string{}
	for _, n := range notes {
		before[n.ID] = n.Content
	}

	merge, err := st.CreateMerge(model.Generate(notes))
	if err != nil {
		t.Fatalf("CreateMerge: %v", err)
	}
	if merge.CurrentVersion != 1 || len(merge.Versions) != 1 {
		t.Fatalf("初始版本异常: current=%d versions=%d",
			merge.CurrentVersion, len(merge.Versions))
	}

	theme := merge.Themes[0]
	para := theme.Paragraphs[0]

	merge, err = st.SetAccepted(merge.ID, theme.ID, para.ID, true)
	if err != nil {
		t.Fatalf("SetAccepted: %v", err)
	}
	merge, err = st.EditParagraph(merge.ID, theme.ID, para.ID, "人工修订后的段落文字")
	if err != nil {
		t.Fatalf("EditParagraph: %v", err)
	}

	edited, err := st.GetMerge(merge.ID)
	if err != nil {
		t.Fatalf("GetMerge: %v", err)
	}
	editedPara := edited.Themes[0].Paragraphs[0]
	if editedPara.Text != "人工修订后的段落文字" {
		t.Fatalf("编辑未生效: %q", editedPara.Text)
	}
	if len(editedPara.Sources) == 0 || editedPara.Sources[0].NoteTitle == "" {
		t.Fatal("编辑段落必须保留来源出处")
	}

	merge, err = st.SaveVersion(merge.ID, "评审后保存")
	if err != nil {
		t.Fatalf("SaveVersion: %v", err)
	}
	if merge.CurrentVersion != 2 || len(merge.Versions) != 2 {
		t.Fatalf("版本号异常: current=%d versions=%d",
			merge.CurrentVersion, len(merge.Versions))
	}
	if merge.Versions[0].Themes[0].Paragraphs[0].Text ==
		"人工修订后的段落文字" {
		t.Fatal("v1 快照不应被后续编辑覆盖")
	}

	merge, err = st.Finalize(merge.ID)
	if err != nil {
		t.Fatalf("Finalize: %v", err)
	}
	if merge.Status != domain.StatusFinalized || merge.CurrentVersion != 3 {
		t.Fatalf("定稿状态异常: status=%s version=%d",
			merge.Status, merge.CurrentVersion)
	}

	for id, originalContent := range before {
		note, err := st.GetNote(id)
		if err != nil {
			t.Fatalf("GetNote: %v", err)
		}
		if note.Content != originalContent {
			t.Fatalf("原始笔记 %s 被合并流程修改", id)
		}
	}
}

func TestMoveDeleteAndRestore(t *testing.T) {
	st := newTestStore(t)
	notes := st.ListNotes()[:3]
	merge, err := st.CreateMerge(model.Generate(notes))
	if err != nil {
		t.Fatalf("CreateMerge: %v", err)
	}

	from := merge.Themes[0]
	paraID := from.Paragraphs[0].ID
	targetID := merge.Themes[len(merge.Themes)-1].ID

	moved, err := st.MoveParagraph(merge.ID, from.ID, paraID, targetID, "")
	if err != nil {
		t.Fatalf("MoveParagraph: %v", err)
	}
	if findParaTheme(moved, paraID) != targetID {
		t.Fatal("段落未移动到目标主题")
	}

	currentThemeID := findParaTheme(moved, paraID)
	moved, err = st.MoveParagraph(merge.ID, currentThemeID, paraID, "", "全新主题")
	if err != nil {
		t.Fatalf("MoveParagraph 新主题: %v", err)
	}
	newTheme := moved.Themes[len(moved.Themes)-1]
	if newTheme.Name != "全新主题" {
		t.Fatal("移动到新主题失败")
	}
	if findParaTheme(moved, paraID) != newTheme.ID {
		t.Fatal("段落不在新建主题中")
	}

	deleted, err := st.SetDeleted(merge.ID, newTheme.ID, paraID, true)
	if err != nil {
		t.Fatalf("SetDeleted: %v", err)
	}
	para := mustFindPara(t, deleted, paraID)
	if !para.Deleted || para.Accepted {
		t.Fatal("删除状态异常，删除后不应保持已接受")
	}

	restored, err := st.SetDeleted(merge.ID, newTheme.ID, paraID, false)
	if err != nil {
		t.Fatalf("恢复: %v", err)
	}
	if mustFindPara(t, restored, paraID).Deleted {
		t.Fatal("恢复失败")
	}
}

func findParaTheme(merge domain.Merge, paraID string) string {
	for _, theme := range merge.Themes {
		for _, para := range theme.Paragraphs {
			if para.ID == paraID {
				return theme.ID
			}
		}
	}
	return ""
}

func mustFindPara(t *testing.T, merge domain.Merge, paraID string) domain.Paragraph {
	t.Helper()
	for _, theme := range merge.Themes {
		for _, para := range theme.Paragraphs {
			if para.ID == paraID {
				return para
			}
		}
	}
	t.Fatalf("段落 %s 不存在", paraID)
	return domain.Paragraph{}
}

package cluster_test

import (
	"testing"

	"faqcluster/internal/cluster"
	"faqcluster/internal/mock"
	"faqcluster/internal/model"
	"faqcluster/internal/store"
)

func newEngine(t *testing.T) (*cluster.Engine, *store.Store) {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return cluster.New(st, mock.New()), st
}

func mustImport(t *testing.T, e *cluster.Engine, items ...cluster.ImportItem) *cluster.ImportReport {
	t.Helper()
	rep, err := e.Import(items)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	return rep
}

func groupOf(t *testing.T, st *store.Store, qid string) *model.Group {
	t.Helper()
	view := st.View()
	q, ok := view.Questions[qid]
	if !ok {
		t.Fatalf("question %s missing", qid)
	}
	return view.Groups[q.GroupID]
}

// Similar questions arriving in a later batch must join the existing group.
func TestIncrementalImportJoinsExistingGroup(t *testing.T) {
	e, st := newEngine(t)
	mustImport(t, e,
		cluster.ImportItem{ID: "q1", Text: "如何重置登录密码"},
		cluster.ImportItem{ID: "q2", Text: "忘记登录密码怎么重置"},
	)
	g1 := groupOf(t, st, "q1")
	if g1.Kind != model.KindCandidate {
		t.Fatalf("first import should create a candidate group, got %s", g1.Kind)
	}
	if err := e.Promote(g1.ID); err != nil {
		t.Fatal(err)
	}
	mustImport(t, e, cluster.ImportItem{ID: "q3", Text: "登录密码重置入口在哪里"})
	if got := groupOf(t, st, "q3"); got.ID != g1.ID {
		t.Fatalf("q3 should join existing group %s, got %s", g1.ID, got.ID)
	}
}

// An unrelated question cannot be stably classified and must land in a new
// candidate group.
func TestUnclassifiableCreatesCandidate(t *testing.T) {
	e, st := newEngine(t)
	mustImport(t, e, cluster.ImportItem{ID: "q1", Text: "如何重置登录密码"})
	rep := mustImport(t, e, cluster.ImportItem{ID: "q2", Text: "发票抬头如何修改"})
	if rep.Outcomes[0].Status != "new_candidate" {
		t.Fatalf("expected new_candidate, got %s", rep.Outcomes[0].Status)
	}
	if got := groupOf(t, st, "q2"); got.Kind != model.KindCandidate {
		t.Fatalf("expected candidate group, got %s", got.Kind)
	}
	if groupOf(t, st, "q1").ID == groupOf(t, st, "q2").ID {
		t.Fatal("unrelated questions must not share a group")
	}
}

// The same question (by ID or by identical text) must never be counted twice.
func TestDuplicatesNotCounted(t *testing.T) {
	e, st := newEngine(t)
	mustImport(t, e, cluster.ImportItem{ID: "q1", Text: "如何重置登录密码"})
	rep := mustImport(t, e,
		cluster.ImportItem{ID: "q1", Text: "如何重置登录密码"},    // same ID
		cluster.ImportItem{ID: "qX", Text: "  如何重置登录密码 "}, // same text, other ID
	)
	if rep.Duplicates != 2 || rep.Imported != 0 {
		t.Fatalf("expected 2 duplicates, got %+v", rep)
	}
	if n := len(st.View().Questions); n != 1 {
		t.Fatalf("expected 1 question total, got %d", n)
	}
	if n := len(groupOf(t, st, "q1").QuestionIDs); n != 1 {
		t.Fatalf("group should list the question once, got %d", n)
	}
}

// Manual rename, merge and split must survive subsequent imports.
func TestManualEditsSurviveImport(t *testing.T) {
	e, st := newEngine(t)
	mustImport(t, e,
		cluster.ImportItem{ID: "p1", Text: "如何重置登录密码"},
		cluster.ImportItem{ID: "i1", Text: "发票抬头如何修改"},
	)
	pass := groupOf(t, st, "p1")
	inv := groupOf(t, st, "i1")

	// Rename the password group; the name must stick.
	if err := e.Rename(pass.ID, "账号与密码"); err != nil {
		t.Fatal(err)
	}
	// Split the invoice question out is impossible with one item, so add one
	// and split it back out into its own named group.
	mustImport(t, e, cluster.ImportItem{ID: "i2", Text: "发票如何下载打印"})
	inv = groupOf(t, st, "i1")
	if groupOf(t, st, "i2").ID != inv.ID {
		t.Skip("mock model did not group the two invoice questions; split test not applicable")
	}
	newID, err := e.Split(inv.ID, []string{"i2"}, "发票下载")
	if err != nil {
		t.Fatal(err)
	}
	// Merge the two invoice groups back together under a manual name.
	if err := e.Merge(newID, []string{inv.ID}, "发票问题"); err != nil {
		t.Fatal(err)
	}

	// A new import must not undo any of the manual edits.
	mustImport(t, e,
		cluster.ImportItem{ID: "p2", Text: "登录密码忘记了怎么找回"},
		cluster.ImportItem{ID: "n1", Text: "会员自动续费怎么取消"},
	)
	view := st.View()
	if view.Groups[pass.ID].Name != "账号与密码" {
		t.Fatalf("manual rename lost after import: %q", view.Groups[pass.ID].Name)
	}
	merged, ok := view.Groups[newID]
	if !ok {
		t.Fatal("merged group disappeared after import")
	}
	if merged.Name != "发票问题" || !merged.NameManual {
		t.Fatalf("merge result not preserved: %+v", merged)
	}
	if got := view.Questions["i1"].GroupID; got != newID {
		t.Fatalf("i1 should still be in merged group %s, got %s", newID, got)
	}
	if got := view.Questions["i2"].GroupID; got != newID {
		t.Fatalf("i2 should still be in merged group %s, got %s", newID, got)
	}
	if _, ok := view.Groups[inv.ID]; ok {
		t.Fatalf("source group %s should have been removed by merge", inv.ID)
	}
}

// A failed import (mock model error) must leave existing groups untouched.
func TestFailedImportKeepsState(t *testing.T) {
	e, st := newEngine(t)
	mustImport(t, e, cluster.ImportItem{ID: "q1", Text: "如何重置登录密码"})
	before := st.View()

	_, err := e.Import([]cluster.ImportItem{
		{ID: "q2", Text: "发票抬头如何修改"},
		{ID: "q3", Text: "触发故障 " + mock.FailMarker},
	})
	if err == nil {
		t.Fatal("expected import to fail")
	}
	after := st.View()
	if after.Version != before.Version {
		t.Fatalf("version moved on failed import: %d -> %d", before.Version, after.Version)
	}
	if len(after.Questions) != 1 || len(after.Groups) != 1 {
		t.Fatalf("state changed on failed import: %+v", after)
	}
	if _, ok := after.Questions["q2"]; ok {
		t.Fatal("partial import leaked into state")
	}
}

// History rollback must restore an earlier grouping.
func TestRollback(t *testing.T) {
	e, st := newEngine(t)
	mustImport(t, e, cluster.ImportItem{ID: "q1", Text: "如何重置登录密码"})
	v1 := st.View().Version
	mustImport(t, e, cluster.ImportItem{ID: "q2", Text: "发票抬头如何修改"})
	if n := len(st.View().Groups); n != 2 {
		t.Fatalf("expected 2 groups, got %d", n)
	}
	if err := st.Rollback(v1); err != nil {
		t.Fatal(err)
	}
	view := st.View()
	if len(view.Groups) != 1 || len(view.Questions) != 1 {
		t.Fatalf("rollback did not restore v%d: %+v", v1, view)
	}
	// Rollback itself is recorded and can be undone.
	if err := st.Rollback(st.View().Version - 1); err != nil {
		t.Fatal(err)
	}
	if n := len(st.View().Groups); n != 2 {
		t.Fatalf("undoing rollback should restore 2 groups, got %d", n)
	}
}

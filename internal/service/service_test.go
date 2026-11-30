package service

import (
	"testing"

	"learningpath/internal/domain"
	"learningpath/internal/store"
)

func newTestStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(t.TempDir() + "/db.json")
	if err != nil {
		t.Fatal(err)
	}
	err = st.Update(func(db *domain.DB) error {
		db.Materials = map[string]domain.Material{
			"a":  {ID: "a", Title: "A", Status: domain.StatusOnline},
			"b":  {ID: "b", Title: "B", Status: domain.StatusOnline, Prerequisites: []string{"a"}},
			"c":  {ID: "c", Title: "C", Status: domain.StatusOnline, Prerequisites: []string{"b"}},
			"v1": {ID: "v1", Title: "旧版", Status: domain.StatusOffline, ReplacementID: "v2"},
			"v2": {ID: "v2", Title: "新版", Status: domain.StatusOnline, Replaces: "v1"},
		}
		db.Courses = map[string]domain.Course{
			"course": {
				ID: "course", Name: "测试课",
				Versions: map[string]domain.CourseVersion{
					"v1": {Version: "v1", MaterialIDs: []string{"c", "b", "a"}},
					"v2": {Version: "v2", MaterialIDs: []string{"a", "b", "c", "v2"}},
				},
			},
		}
		db.Learners = map[string]domain.Learner{
			"learner": {
				ID: "learner", Name: "学员",
				Enrollments: map[string]domain.LearnerEnrollment{
					"course": {
						CourseID: "course", Version: "v1",
						Completions: map[string]domain.Completion{
							"a": {MaterialID: "a", Title: "A"},
							"b": {MaterialID: "b", Title: "B"},
						},
					},
				},
			},
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestReorderKeepsCompletions(t *testing.T) {
	st := newTestStore(t)
	svc := New(st)

	view, err := svc.GetPath("course", "v1", "learner")
	if err != nil {
		t.Fatal(err)
	}
	done := 0
	for _, node := range view.Nodes {
		if node.Completed {
			done++
		}
	}
	if done != 2 {
		t.Fatalf("expected 2 completed nodes, got %d", done)
	}

	if _, err := svc.Reorder("course", "v1"); err != nil {
		t.Fatalf("reorder: %v", err)
	}
	view, err = svc.GetPath("course", "v1", "learner")
	if err != nil {
		t.Fatal(err)
	}
	if len(view.OrderedIDs) != 3 || view.OrderedIDs[0] != "a" || view.OrderedIDs[2] != "c" {
		t.Fatalf("unexpected order after reorder: %v", view.OrderedIDs)
	}
	done = 0
	for _, node := range view.Nodes {
		if node.Completed {
			done++
		}
	}
	if done != 2 {
		t.Fatalf("completions lost after reorder: %d remain", done)
	}
}

func TestSwitchVersionCarriesCompletions(t *testing.T) {
	st := newTestStore(t)
	svc := New(st)

	// learner also finished the old version material
	if err := svc.Complete("learner", "course", "v1"); err != nil {
		t.Fatal(err)
	}

	enr, err := svc.SwitchVersion("learner", "course", "v2")
	if err != nil {
		t.Fatal(err)
	}
	if enr.Version != "v2" {
		t.Fatalf("version not switched: %s", enr.Version)
	}
	if _, ok := enr.Completions["a"]; !ok {
		t.Fatal("completion of a lost after version switch")
	}
	if _, ok := enr.Completions["b"]; !ok {
		t.Fatal("completion of b lost after version switch")
	}
	carried, ok := enr.Completions["v2"]
	if !ok {
		t.Fatalf("old-version completion should carry over to v2, got %+v", enr.Completions)
	}
	if !carried.CarriedOver {
		t.Fatal("carried-over completion must be flagged")
	}
}

func TestConflictRejectsReorder(t *testing.T) {
	st := newTestStore(t)
	svc := New(st)
	err := st.Update(func(db *domain.DB) error {
		db.Courses["course"].Versions["broken"] = domain.CourseVersion{
			Version:     "broken",
			MaterialIDs: []string{"a", "ghost"},
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	view, err := svc.Reorder("course", "broken")
	if err != ErrConflict {
		t.Fatalf("expected ErrConflict, got %v", err)
	}
	if !view.Conflict || len(view.OrderedIDs) != 2 || view.OrderedIDs[1] != "ghost" {
		t.Fatalf("original path must be retained, got %+v", view)
	}
}

package store

import (
	"sync"
	"testing"

	"resumereview/internal/model"
)

func TestConcurrentUpdatesNoLostWrite(t *testing.T) {
	st, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c := &model.Candidate{
		ID:        "cand-test",
		Name:      "测试",
		CreatedAt: "2026-01-01T00:00:00Z",
		Versions:  []model.ResumeVersion{{ID: "cand-test-001", Values: map[string]string{}}},
		Fields:    map[string]*model.FieldState{},
	}
	if err := st.Create(c); err != nil {
		t.Fatal(err)
	}

	const n = 30
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := st.Update("cand-test", func(c *model.Candidate) error {
				c.Seq++
				return nil
			})
			if err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()

	got, err := st.Get("cand-test")
	if err != nil {
		t.Fatal(err)
	}
	if got.Seq != n {
		t.Fatalf("并发更新丢失: seq = %d, 期望 %d", got.Seq, n)
	}
}

func TestGetMissingReturnsSentinel(t *testing.T) {
	st, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Get("nope"); err != ErrNotFound {
		t.Fatalf("期望 ErrNotFound, 实际 %v", err)
	}
}

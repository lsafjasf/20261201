package store

import (
	"errors"
	"testing"
)

func TestConfigRoundTrip(t *testing.T) {
	st, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cfg := ConfigDoc{DocDir: "/tmp/docs", Model: "m", ModelURL: "http://x", UpdatedAt: "now"}
	if err := st.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	got, err := st.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if got.DocDir != cfg.DocDir || got.ModelURL != cfg.ModelURL {
		t.Fatalf("配置往返不一致: %+v", got)
	}
}

func TestSavedSearchLifecycle(t *testing.T) {
	st, _ := New(t.TempDir())
	first, err := st.AddSaved(SavedSearch{Query: "q1", Results: []Hit{{RelPath: "a"}}})
	if err != nil {
		t.Fatal(err)
	}
	second, err := st.AddSaved(SavedSearch{Query: "q2"})
	if err != nil {
		t.Fatal(err)
	}
	if first.ID == second.ID {
		t.Fatal("保存记录 ID 应递增")
	}
	doc, _ := st.LoadSaved()
	if len(doc.Items) != 2 {
		t.Fatalf("应有 2 条记录，实际 %d", len(doc.Items))
	}
	if err := st.DeleteSaved(first.ID); err != nil {
		t.Fatal(err)
	}
	err = st.DeleteSaved(999)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("删除不存在记录应返回 ErrNotFound，实际 %v", err)
	}
}

func TestLoadMissingFile(t *testing.T) {
	st, _ := New(t.TempDir())
	var cfg ConfigDoc
	if err := st.Load("config.json", &cfg); err != nil {
		t.Fatalf("缺失文件不应报错: %v", err)
	}
}

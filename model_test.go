package main

import "testing"

func TestMockModelMergesPhrasings(t *testing.T) {
	model := NewMockModel()
	questions := []string{
		"如何导出报表？",
		"报表怎么导出",
		"报表导出的入口在哪",
		"Excel 报表怎么下载",
		"数据报表能导成 CSV 吗",
		"导出按钮点了没反应",
	}
	base := model.Classify(questions[0])
	if base.Signature != "intent:export-report" {
		t.Fatalf("expected export signature, got %s", base.Signature)
	}
	for _, question := range questions[1:] {
		got := model.Classify(question)
		if got.Signature != base.Signature {
			t.Errorf("question %q classified as %s, want %s", question, got.Signature, base.Signature)
		}
		if score := model.Similarity(questions[0], question); score < 0.99 {
			t.Errorf("same intent similarity %q = %.2f, want 1", question, score)
		}
	}
}

func TestMockModelPrefersSpecificIntent(t *testing.T) {
	model := NewMockModel()
	got := model.Classify("导入模板在哪里下载")
	if got.Signature != "intent:bulk-import" {
		t.Fatalf("bulk import phrase classified as %s", got.Signature)
	}
	if model.Threshold <= 0 || model.Threshold >= 1 {
		t.Fatalf("threshold out of range: %.2f", model.Threshold)
	}
	info := model.Info()
	if info.Name == "" || info.Version == "" || info.Mode != "deterministic / offline" {
		t.Fatalf("unexpected model info: %#v", info)
	}
}

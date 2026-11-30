package main

import "testing"

func TestClassify(t *testing.T) {
	cases := map[string]string{
		"项目目标是三个月内上线": GroupGoal,
		"结论：方案可行":     GroupConclusion,
		"风险：进度可能延误":   GroupRisk,
		"待确认：交付日期":    GroupPending,
		"没有任何关键词的一句话": GroupPending,
	}
	for in, want := range cases {
		if got := classify(in); got != want {
			t.Errorf("classify(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMergeDedup(t *testing.T) {
	p := &Project{}
	p.mergeMaterial("来源A", "项目目标是三个月内上线。")
	p.mergeMaterial("来源B", "项目目标是三个月内上线。")
	if len(p.Items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(p.Items))
	}
	if len(p.Items[0].Sources) != 2 {
		t.Fatalf("expected 2 sources, got %v", p.Items[0].Sources)
	}
}

func TestMergeConflict(t *testing.T) {
	p := &Project{}
	p.mergeMaterial("来源A", "风险：多来源口径不一致可能导致合并错误。")
	p.mergeMaterial("来源B", "风险：多来源口径不一致，可能导致合并结果出现偏差。")
	if len(p.Items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(p.Items))
	}
	if len(p.Items[0].Variants) != 1 {
		t.Fatalf("expected 1 variant, got %v", p.Items[0].Variants)
	}
	if p.Items[0].Variants[0].Sources[0] != "来源B" {
		t.Fatalf("variant source missing: %v", p.Items[0].Variants[0])
	}
}

func TestLockedItemNotUpdated(t *testing.T) {
	p := &Project{}
	p.mergeMaterial("来源A", "项目目标是三个月内上线。")
	p.Items[0].Locked = true
	report := p.mergeMaterial("来源B", "项目目标是三个月内上线。")
	if len(p.Items) != 1 || len(p.Items[0].Sources) != 1 {
		t.Fatalf("locked item was modified: %+v", p.Items[0])
	}
	if len(report.Skipped) != 1 {
		t.Fatalf("expected 1 skipped, got %v", report.Skipped)
	}
}

func TestSnapshotAndRestoreData(t *testing.T) {
	p := &Project{}
	p.mergeMaterial("来源A", "结论：方案可行。")
	v1 := p.snapshot("merge", "v1")
	p.Items[0].Text = "结论：方案不可行"
	p.snapshot("edit", "v2")
	ver := p.findVersion(v1)
	if ver == nil || ver.Items[0].Text != "结论：方案可行" {
		t.Fatalf("snapshot not isolated: %+v", ver)
	}
}

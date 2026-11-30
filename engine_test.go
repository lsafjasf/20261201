package main

import "testing"

func testRuleSet() *RuleSet {
	return &RuleSet{
		ID: "rs-t", Name: "测试规范", Version: 3,
		Rules: []Rule{
			{ID: "r-a", Name: "品牌名", Pattern: `brandgo`, Message: "m1", Suggestion: "s1", Severity: "error", Enabled: true},
			{ID: "r-b", Name: "极限词", Pattern: `最好`, Message: "m2", Suggestion: "s2", Severity: "warn", Enabled: true},
			{ID: "r-off", Name: "停用规则", Pattern: `brandgo`, Message: "m3", Severity: "info", Enabled: false},
		},
	}
}

func TestSplitSentences(t *testing.T) {
	got := splitSentences("第一句。第二句！\n第三句")
	if len(got) != 3 || got[0] != "第一句。" || got[2] != "第三句" {
		t.Fatalf("unexpected sentences: %#v", got)
	}
}

func TestConflictFindings(t *testing.T) {
	res := checkText("brandgo 是最好的。", testRuleSet(), nil)
	if len(res) != 1 {
		t.Fatalf("want 1 sentence, got %d", len(res))
	}
	if !res[0].Conflict {
		t.Fatal("expected conflict=true for multiple rule hits")
	}
	// 2 条启用规则 + mock 模型的绝对化用语提示
	if len(res[0].Findings) != 3 {
		t.Fatalf("want 3 findings, got %d", len(res[0].Findings))
	}
	for _, f := range res[0].Findings {
		if f.RuleSetVersion != 3 {
			t.Fatalf("finding missing ruleset version: %+v", f)
		}
	}
}

func TestApprovedExceptionMarksFinding(t *testing.T) {
	exc := []Exception{{RuleSetID: "rs-t", RuleID: "r-a", Scope: "brandgo", Status: "approved"}}
	res := checkText("brandgo 登场。", testRuleSet(), exc)
	if len(res) != 1 || !res[0].Findings[0].Excepted {
		t.Fatalf("expected first finding excepted: %+v", res)
	}
}

func TestMockModelDeterministic(t *testing.T) {
	long := "这是一个非常非常长的句子，长到一定会触发本地 mock 模型的长句检测逻辑没错。"
	found := mockModelFindings(long)
	if len(found) == 0 {
		t.Fatal("expected mock model findings")
	}
	for _, f := range found {
		if f.Source != "mock-model" {
			t.Fatalf("unexpected source %q", f.Source)
		}
	}
}

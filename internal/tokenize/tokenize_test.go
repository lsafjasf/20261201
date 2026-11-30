package tokenize

import "testing"

func TestTokensChinese(t *testing.T) {
	toks := Tokens("如何配置数据库连接池")
	want := map[string]bool{
		"如何": true, "配置": true, "数据": true, "据库": true,
		"连接": true, "接池": true,
	}
	got := map[string]bool{}
	for _, tok := range toks {
		got[tok] = true
	}
	for w := range want {
		if !got[w] {
			t.Fatalf("缺少二元组 %q，实际 tokens=%v", w, toks)
		}
	}
}

func TestTokensMixedAndStopwords(t *testing.T) {
	toks := Tokens("How to 配置 the database 连接")
	joined := map[string]bool{}
	for _, tok := range toks {
		joined[tok] = true
	}
	if joined["the"] || joined["to"] {
		t.Fatalf("英文停用词未被过滤: %v", toks)
	}
	for _, w := range []string{"how", "database", "配置", "连接"} {
		if !joined[w] {
			t.Fatalf("缺少 token %q，实际 %v", w, toks)
		}
	}
}

func TestWeightedBigramsHeavier(t *testing.T) {
	w := Weighted("数据库")
	if w["数据"] <= w["数"] {
		t.Fatalf("二元组权重应高于单字: %v", w)
	}
}

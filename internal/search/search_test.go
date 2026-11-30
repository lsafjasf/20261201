package search

import (
	"strings"
	"testing"
	"time"

	"docsearch/internal/store"
)

func TestScoreRanksRelevantFirst(t *testing.T) {
	idx := store.IndexDoc{
		Root:    "/docs",
		BuiltAt: time.Now(),
		Files: []store.FileMeta{
			{RelPath: "db.md", AbsPath: "/docs/db.md", ModTime: time.Now(), ParaIDs: []int{0}},
			{RelPath: "cache.md", AbsPath: "/docs/cache.md", ModTime: time.Now(), ParaIDs: []int{1}},
		},
		Paragraphs: []store.Paragraph{
			{ID: 0, RelPath: "db.md", StartLine: 1, EndLine: 1, Text: "数据库连接池通过参数 maxOpenConns 配置大小。"},
			{ID: 1, RelPath: "cache.md", StartLine: 1, EndLine: 1, Text: "缓存用于加速热点数据的读取。"},
		},
		ParaCount: 2,
	}

	results := New().Score(idx, "如何配置数据库连接池", nil, 10)
	if len(results) == 0 {
		t.Fatal("应至少命中一个段落")
	}
	if results[0].RelPath != "db.md" {
		t.Fatalf("最相关结果应为 db.md，实际 %s", results[0].RelPath)
	}
	if !strings.Contains(results[0].Snippet, "<mark>") {
		t.Fatalf("摘要应包含高亮标记: %s", results[0].Snippet)
	}
}

func TestScoreNoMatch(t *testing.T) {
	idx := store.IndexDoc{Paragraphs: []store.Paragraph{
		{ID: 0, Text: "完全无关的内容，讲天气。"},
	}}
	if got := New().Score(idx, "quantum entanglement", nil, 5); len(got) != 0 {
		t.Fatalf("无关查询不应命中，实际 %d 条", len(got))
	}
}

func TestSnippetEscapesHTML(t *testing.T) {
	weights := map[string]float64{"脚本": 3}
	got := Snippet("恶意 <script> 脚本注入</script>", weights)
	if strings.Contains(got, "<script>") {
		t.Fatalf("HTML 未转义: %s", got)
	}
	if !strings.Contains(got, "<mark>脚本</mark>") {
		t.Fatalf("应高亮关键词且保持转义: %s", got)
	}
}

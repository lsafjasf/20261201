package report

import (
	"strings"
	"testing"
)

func TestMarkdownRoundTrip(t *testing.T) {
	original := &Report{
		ID:    "r1",
		Title: `季度 "来源" 报告`,
		Paragraphs: []Paragraph{
			{ID: "p-a", Text: "第一段引用 [1]。\n第二行仍属于同一段。"},
			{ID: "p-b", Text: "第二段引用 [2]，再次引用 [1]。"},
		},
		Sources: []Source{
			{
				ID: "s1", Number: 1, Title: "完整来源", URL: "https://example.com/a",
				Author: "作者甲", Publisher: "发布者甲", PublishedAt: "2026-11-01",
				AccessedAt: "2026-12-01", Note: "重要背景",
			},
			{ID: "s2", Number: 2, Title: MissingTitle, Missing: true},
		},
	}

	markdown, err := ExportMarkdown(original)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(markdown, "### 2. ⚠️ 缺失来源") {
		t.Fatalf("missing marker not exported:\n%s", markdown)
	}

	imported, err := ImportMarkdown(markdown)
	if err != nil {
		t.Fatal(err)
	}
	if imported.Title != original.Title {
		t.Fatalf("title changed: %q != %q", imported.Title, original.Title)
	}
	if len(imported.Paragraphs) != 2 || len(imported.Sources) != 2 {
		t.Fatalf("structure changed: %+v", imported)
	}
	if imported.Paragraphs[0].ID != "p-a" || imported.Paragraphs[0].Text != original.Paragraphs[0].Text {
		t.Fatalf("paragraph changed: %+v", imported.Paragraphs[0])
	}
	if imported.Sources[0].URL != original.Sources[0].URL ||
		imported.Sources[0].Author != "作者甲" ||
		imported.Sources[0].Note != "重要背景" {
		t.Fatalf("source metadata changed: %+v", imported.Sources[0])
	}
	if !imported.Sources[1].Missing || imported.Sources[1].Title != MissingTitle {
		t.Fatalf("missing source not restored: %+v", imported.Sources[1])
	}
}

func TestImportNormalizesInconsistentMarkdown(t *testing.T) {
	input := `# 导入报告

只引用第二个来源 [2]。

## 来源

### 1. 孤立来源
- URL: https://orphan.example

### 2. 实际来源
- URL: https://used.example
`
	r, err := ImportMarkdown(input)
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Paragraphs[0].Text; got != "只引用第二个来源 [1]。" {
		t.Fatalf("citation not normalized: %q", got)
	}
	if len(r.Sources) != 1 || r.Sources[0].Title != "实际来源" || r.Sources[0].Number != 1 {
		t.Fatalf("orphan not removed: %+v", r.Sources)
	}
}

func TestMarkdownRoundTripWithHeadingLikeParagraph(t *testing.T) {
	original := &Report{
		Title: "边界文本",
		Paragraphs: []Paragraph{
			{ID: "p1", Text: "正文里出现的小标题：\n## 来源\n这仍然属于同一段 [1]。"},
		},
		Sources: []Source{{ID: "s1", Number: 1, Title: "来源", URL: "https://example.com"}},
	}
	markdown, err := ExportMarkdown(original)
	if err != nil {
		t.Fatal(err)
	}
	imported, err := ImportMarkdown(markdown)
	if err != nil {
		t.Fatal(err)
	}
	if len(imported.Paragraphs) != 1 || imported.Paragraphs[0].Text != original.Paragraphs[0].Text {
		t.Fatalf("paragraph with heading-like text changed: %+v", imported.Paragraphs)
	}
	if len(imported.Sources) != 1 || imported.Sources[0].URL != "https://example.com" {
		t.Fatalf("sources changed: %+v", imported.Sources)
	}
}

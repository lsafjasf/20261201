package report

import (
	"strings"
	"testing"
)

func testReport() *Report {
	return &Report{
		ID:    "r1",
		Title: "测试报告",
		Paragraphs: []Paragraph{
			{ID: "p1", Text: "先说第二个来源 [2]，再引用第一个 [1]。"},
			{ID: "p2", Text: "重复引用 [2]，并合并 [1][2]。"},
		},
		Sources: []Source{
			{ID: "s1", Number: 1, Title: "来源一", URL: "https://one.example"},
			{ID: "s2", Number: 2, Title: "来源二", URL: "https://two.example"},
			{ID: "s3", Number: 3, Title: "孤立来源", URL: "https://orphan.example"},
		},
	}
}

func TestNormalizeOrdersAndDropsOrphans(t *testing.T) {
	r := testReport()
	Normalize(r)

	if got := r.Paragraphs[0].Text; got != "先说第二个来源 [1]，再引用第一个 [2]。" {
		t.Fatalf("unexpected first paragraph: %q", got)
	}
	if len(r.Sources) != 2 {
		t.Fatalf("expected 2 sources, got %d", len(r.Sources))
	}
	if r.Sources[0].Title != "来源二" || r.Sources[0].Number != 1 {
		t.Fatalf("first source not renumbered: %+v", r.Sources[0])
	}
	if r.Sources[1].Title != "来源一" || r.Sources[1].Number != 2 {
		t.Fatalf("second source not renumbered: %+v", r.Sources[1])
	}
}

func TestNormalizeRemovesSourceAfterParagraphEdit(t *testing.T) {
	r := testReport()
	r.Paragraphs[0].Text = "现在只引用第二段来源 [2]。"
	r.Paragraphs[1].Text = ""
	Normalize(r)

	if len(r.Sources) != 1 || r.Sources[0].Title != "来源二" || r.Sources[0].Number != 1 {
		t.Fatalf("expected only source 2 renumbered to 1: %+v", r.Sources)
	}
	if strings.Contains(r.Paragraphs[0].Text, "[2]") {
		t.Fatalf("citation was not renumbered: %q", r.Paragraphs[0].Text)
	}
}

func TestNormalizeKeepsProminentMissingSource(t *testing.T) {
	r := &Report{
		Paragraphs: []Paragraph{{ID: "p", Text: "有来源 [1]，也有未知来源 [7]。"}},
		Sources:    []Source{{ID: "s", Number: 1, Title: "可用来源", URL: "https://example.com"}},
	}
	Normalize(r)

	if len(r.Sources) != 2 {
		t.Fatalf("expected missing placeholder, got %+v", r.Sources)
	}
	missing := r.Sources[1]
	if !missing.Missing || missing.Title != MissingTitle || missing.Number != 2 {
		t.Fatalf("unexpected missing source: %+v", missing)
	}
}

func TestMergeSourcesCollapsesCitationsAndMetadata(t *testing.T) {
	r := testReport()
	r.Sources[0].Publisher = "出版社甲"
	r.Sources[1].Author = "作者乙"

	if err := MergeSources(r, 1, []int{2}); err != nil {
		t.Fatal(err)
	}
	if len(r.Sources) != 1 {
		t.Fatalf("expected one merged source: %+v", r.Sources)
	}
	if strings.Contains(r.Paragraphs[0].Text, "[2]") || strings.Contains(r.Paragraphs[1].Text, "[2]") {
		t.Fatalf("citations were not merged: %+v", r.Paragraphs)
	}
	merged := r.Sources[0]
	if merged.Title != "来源一" || merged.Publisher != "出版社甲" || merged.Author != "作者乙" {
		t.Fatalf("metadata was not combined: %+v", merged)
	}
}

func TestNormalizeCollapsesAdjacentDuplicateCitations(t *testing.T) {
	r := &Report{
		Paragraphs: []Paragraph{{ID: "p", Text: "重复 [1] [1] 和组内 [1, 1]。"}},
		Sources:    []Source{{ID: "s", Number: 1, Title: "来源", URL: "https://example.com"}},
	}
	Normalize(r)
	if got := r.Paragraphs[0].Text; got != "重复 [1] 和组内 [1]。" {
		t.Fatalf("unexpected text: %q", got)
	}
}

func TestMergeSourcesRejectsMissingKeep(t *testing.T) {
	r := testReport()
	if err := MergeSources(r, 99, []int{1, 2}); err == nil {
		t.Fatal("expected missing keep source to be rejected")
	}
}

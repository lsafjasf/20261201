package docparse

import (
	"strings"
	"testing"
)

func TestParseMarkdown(t *testing.T) {
	content := "# 标题一\n\n第一段内容。\n\n## 小节\n\n- 列表项 A\n- 列表项 B\n\n结尾段落。\n"
	paras := Parse("doc.md", content)
	if len(paras) != 5 {
		t.Fatalf("expected 5 paragraphs (headings are citable too), got %d: %+v", len(paras), paras)
	}
	if paras[0].Heading != "标题一" || paras[0].Text != "标题一" {
		t.Fatalf("heading paragraph wrong: %+v", paras[0])
	}
	if paras[3].Heading != "小节" || paras[3].Text != "列表项 A\n列表项 B" {
		t.Fatalf("list block should keep heading and strip bullets: %+v", paras[3])
	}
	for i, p := range paras {
		sliced := string([]rune(content)[p.CharStart:p.CharEnd])
		if sliced == "" {
			t.Fatalf("paragraph %d offsets do not map to source", i)
		}
		if !strings.Contains(sliced, strings.Split(p.Text, "\n")[0]) {
			t.Fatalf("paragraph %d slice %q does not cover text %q", i, sliced, p.Text)
		}
		if p.Index != i {
			t.Fatalf("paragraph index mismatch: %d vs %d", p.Index, i)
		}
	}
}

func TestParsePlainText(t *testing.T) {
	content := "第一行\n第二行\n\n第二段\n"
	paras := Parse("notes.txt", content)
	if len(paras) != 2 {
		t.Fatalf("expected 2 paragraphs, got %d", len(paras))
	}
	if paras[0].Text != "第一行\n第二行" {
		t.Fatalf("plain text block wrong: %q", paras[0].Text)
	}
	if !IsSupported("a.MD") || IsSupported("a.pdf") {
		t.Fatal("extension support check is wrong")
	}
}

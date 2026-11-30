package markdown

import (
	"strings"
	"testing"
)

func TestSplitKeepsFencedCodeIntact(t *testing.T) {
	source := strings.Join([]string{
		"# 标题",
		"",
		"普通段落第一行",
		"普通段落第二行",
		"",
		"```go",
		"func main() {",
		"",
		"	println(\"blank line inside code\")",
		"}",
		"```",
		"",
		"- 列表项 A",
		"- 列表项 B",
	}, "\n")

	blocks := Split(source)
	if len(blocks) != 5 {
		t.Fatalf("expected 5 blocks, got %d: %+v", len(blocks), blocks)
	}
	if blocks[0].Kind != "heading" || blocks[1].Kind != "paragraph" {
		t.Fatalf("unexpected kinds: %+v", blocks)
	}
	if blocks[2].Kind != "code" || !strings.Contains(blocks[2].Text, "blank line inside code") {
		t.Fatalf("fenced block was split: %+v", blocks[2])
	}
	if blocks[3].Kind != "list" || blocks[4].Kind != "list" {
		t.Fatalf("list items should be standalone blocks: %+v", blocks)
	}
}

func TestSplitNormalizesCRLF(t *testing.T) {
	blocks := Split("第一段\r\n\r\n第二段\r\n")
	if len(blocks) != 2 {
		t.Fatalf("expected 2 blocks, got %d", len(blocks))
	}
	if blocks[0].Text != "第一段" || blocks[1].Text != "第二段" {
		t.Fatalf("unexpected block text: %+v", blocks)
	}
}

func TestTruncateRunesHandlesChinese(t *testing.T) {
	got := truncateRunes(strings.Repeat("中", 70), 60)
	if len([]rune(got)) != 61 || !strings.HasSuffix(got, "…") {
		t.Fatalf("unexpected truncation: %q", got)
	}
}

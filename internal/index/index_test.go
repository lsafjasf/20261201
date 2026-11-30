package index

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"docsearch/internal/store"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestBuildAndSplit(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.txt"),
		"第一段讲数据库连接池配置。\n第二行。\n\n第二段讲缓存策略。\n")
	writeFile(t, filepath.Join(root, "sub", "b.md"), "# 标题\n\nMarkdown 段落内容。")

	idx, err := Build(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if idx.FileCount != 2 {
		t.Fatalf("文件数 = %d，期望 2", idx.FileCount)
	}
	if idx.ParaCount != 4 {
		t.Fatalf("段落数 = %d，期望 4", idx.ParaCount)
	}
	var first store.Paragraph
	for _, p := range idx.Paragraphs {
		if p.RelPath == "a.txt" && p.StartLine == 1 {
			first = p
		}
	}
	if first.EndLine != 2 || first.StartLine != 1 || first.Text == "" {
		t.Fatalf("段落切分位置错误: %+v", first)
	}
}

func TestStaleDetectsChanges(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "doc.txt")
	writeFile(t, path, "原始内容，关于数据库连接。\n")

	idx, err := Build(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	report, err := Check(idx)
	if err != nil {
		t.Fatal(err)
	}
	if report.Stale {
		t.Fatalf("刚建好的索引不应过期: %+v", report)
	}

	time.Sleep(10 * time.Millisecond)
	writeFile(t, path, "原始内容，关于数据库连接。\n新增了一行缓存说明。\n")
	report, _ = Check(idx)
	if !report.Stale || len(report.Changed) != 1 {
		t.Fatalf("应检测到 1 个修改文件: %+v", report)
	}

	writeFile(t, filepath.Join(root, "new.txt"), "全新的文件。\n")
	report, _ = Check(idx)
	if len(report.Added) != 1 {
		t.Fatalf("应检测到新增文件: %+v", report)
	}

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	report, _ = Check(idx)
	if len(report.Removed) != 1 {
		t.Fatalf("应检测到删除文件: %+v", report)
	}
}

func TestStaleEmptyIndex(t *testing.T) {
	report, err := Check(store.IndexDoc{})
	if err != nil {
		t.Fatal(err)
	}
	if !report.Stale {
		t.Fatal("空索引应视为过期")
	}
}

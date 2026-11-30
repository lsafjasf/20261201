// Package index builds and validates the on-disk paragraph index.
package index

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"docsearch/internal/store"
)

const (
	// MaxFileSize skips huge files to keep indexing responsive.
	MaxFileSize = 10 << 20 // 10 MiB
	sniffBytes  = 512
)

// SupportedExts are the text formats treated as documents.
var SupportedExts = map[string]bool{
	".txt": true, ".md": true, ".markdown": true, ".log": true,
	".csv": true, ".tsv": true, ".json": true, ".yaml": true, ".yml": true,
	".go": true, ".py": true, ".js": true, ".ts": true, ".html": true,
	".css": true, ".xml": true, ".ini": true, ".conf": true, ".sh": true,
	".java": true, ".c": true, ".h": true, ".cpp": true, ".rs": true,
}

// ProgressFunc receives incremental build progress (may be nil).
type ProgressFunc func(p store.Progress)

// Scan lists indexable files under root. Hidden directories are skipped.
func Scan(root string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // skip unreadable entries instead of failing the walk
		}
		name := d.Name()
		if d.IsDir() {
			if name != root && strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(name, ".") {
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() > MaxFileSize {
			return nil
		}
		if !SupportedExts[strings.ToLower(filepath.Ext(name))] {
			return nil
		}
		files = append(files, path)
		return nil
	})
	return files, err
}

// IsBinary reports a NUL byte in the leading sniff bytes.
func IsBinary(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return true
	}
	defer f.Close()
	buf := make([]byte, sniffBytes)
	n, _ := f.Read(buf)
	return bytes.IndexByte(buf[:n], 0) >= 0
}

func hashFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

// SplitParagraphs groups non-empty lines into blank-line separated chunks.
// Every chunk remembers its original 1-based line range.
func SplitParagraphs(text string) []store.Paragraph {
	type raw struct {
		lines []string
		start int
	}
	var raws []raw
	var cur []string
	start := 0
	scanner := bufio.NewScanner(strings.NewReader(text))
	scanner.Buffer(make([]byte, 0, 64*1024), MaxFileSize)
	lineNo := 0
	flush := func() {
		if len(cur) == 0 {
			return
		}
		raws = append(raws, raw{lines: cur, start: start})
		cur = nil
	}
	for scanner.Scan() {
		lineNo++
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			flush()
			continue
		}
		if len(cur) == 0 {
			start = lineNo
		}
		cur = append(cur, line)
	}
	flush()

	out := make([]store.Paragraph, 0, len(raws))
	for i, r := range raws {
		text := strings.Join(r.lines, "\n")
		out = append(out, store.Paragraph{
			ID:        i, // rewritten globally by Build
			StartLine: r.start,
			EndLine:   r.start + len(r.lines) - 1,
			Text:      text,
		})
	}
	return out
}

// Build walks root and produces a fresh IndexDoc.
func Build(root string, onProgress ProgressFunc) (store.IndexDoc, error) {
	started := time.Now()
	prog := store.Progress{Running: true, Phase: "scan", StartedAt: started.Format(time.RFC3339)}
	report := func() {
		if onProgress != nil {
			onProgress(prog)
		}
	}
	report()

	paths, err := Scan(root)
	if err != nil {
		return store.IndexDoc{}, err
	}
	prog.Total = len(paths)
	prog.Phase = "index"
	report()

	idx := store.IndexDoc{Root: root, BuiltAt: time.Now()}
	paraID := 0
	for _, path := range paths {
		prog.Scanned++
		if IsBinary(path) {
			report()
			continue
		}
		info, err := os.Stat(path)
		if err != nil {
			report()
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			report()
			continue
		}
		sum := sha256.Sum256(data)
		rel, err := filepath.Rel(root, path)
		if err != nil {
			rel = filepath.Base(path)
		}
		paras := SplitParagraphs(string(data))
		meta := store.FileMeta{
			RelPath: filepath.ToSlash(rel),
			AbsPath: path,
			Size:    info.Size(),
			ModTime: info.ModTime(),
			Hash:    hex.EncodeToString(sum[:]),
		}
		for i := range paras {
			paras[i].ID = paraID
			paras[i].RelPath = meta.RelPath
			idx.Paragraphs = append(idx.Paragraphs, paras[i])
			meta.ParaIDs = append(meta.ParaIDs, paraID)
			paraID++
		}
		idx.Files = append(idx.Files, meta)
		idx.FileCount++
		prog.Indexed++
		report()
	}
	idx.ParaCount = len(idx.Paragraphs)
	prog.Running = false
	prog.Phase = "done"
	prog.Message = "索引构建完成"
	prog.EndedAt = time.Now().Format(time.RFC3339)
	report()
	return idx, nil
}

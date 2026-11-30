package index

import (
	"os"
	"path/filepath"
	"strconv"

	"docsearch/internal/store"
)

// StaleReport explains why an index is considered stale.
type StaleReport struct {
	Stale   bool     `json:"stale"`
	Added   []string `json:"added"`
	Removed []string `json:"removed"`
	Changed []string `json:"changed"`
	Reason  string   `json:"reason"`
}

// Check compares the persisted index with the current filesystem state.
// Modtime or size mismatch marks a file changed; content hashes are only
// recomputed for those candidates to keep the check cheap.
func Check(idx store.IndexDoc) (StaleReport, error) {
	report := StaleReport{}
	if idx.Root == "" {
		report.Stale = true
		report.Reason = "尚未建立索引"
		return report, nil
	}
	if _, err := os.Stat(idx.Root); err != nil {
		report.Stale = true
		report.Reason = "资料目录不可访问: " + idx.Root
		return report, nil
	}

	paths, err := Scan(idx.Root)
	if err != nil {
		return report, err
	}
	onDisk := make(map[string]string, len(paths)) // rel -> abs
	for _, abs := range paths {
		rel, err := filepath.Rel(idx.Root, abs)
		if err != nil {
			continue
		}
		if IsBinary(abs) {
			continue
		}
		onDisk[filepath.ToSlash(rel)] = abs
	}

	indexed := make(map[string]store.FileMeta, len(idx.Files))
	for _, f := range idx.Files {
		indexed[f.RelPath] = f
	}

	for rel, abs := range onDisk {
		meta, ok := indexed[rel]
		if !ok {
			report.Added = append(report.Added, rel)
			continue
		}
		info, err := os.Stat(abs)
		if err != nil {
			report.Changed = append(report.Changed, rel)
			continue
		}
		if info.Size() != meta.Size || !info.ModTime().Equal(meta.ModTime) {
			hash, err := hashFile(abs)
			if err != nil || hash != meta.Hash {
				report.Changed = append(report.Changed, rel)
			}
		}
	}
	for rel := range indexed {
		if _, ok := onDisk[rel]; !ok {
			report.Removed = append(report.Removed, rel)
		}
	}

	n := len(report.Added) + len(report.Removed) + len(report.Changed)
	report.Stale = n > 0
	if report.Stale {
		report.Reason = describe(report)
	}
	return report, nil
}

func describe(r StaleReport) string {
	parts := make([]string, 0, 3)
	if len(r.Added) > 0 {
		parts = append(parts, "新增 "+plural(len(r.Added), "个文件"))
	}
	if len(r.Changed) > 0 {
		parts = append(parts, "修改 "+plural(len(r.Changed), "个文件"))
	}
	if len(r.Removed) > 0 {
		parts = append(parts, "删除 "+plural(len(r.Removed), "个文件"))
	}
	out := "检测到资料变化："
	for i, p := range parts {
		if i > 0 {
			out += "，"
		}
		out += p
	}
	return out
}

func plural(n int, unit string) string {
	return strconv.Itoa(n) + unit
}

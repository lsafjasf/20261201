package main

import (
	"fmt"
	"sort"
)

var model = MockModel{}

func newID(prefix string, n int) string { return fmt.Sprintf("%s-%d", prefix, n+1) }

// ImportArticles 批量导入：为每篇文章生成候选标签（主题/对象/来源），
// 同义归并后写入，origin=auto、未确认。返回本次运行记录。
func ImportArticles(db *DB, items []Article) Run {
	run := Run{ID: newID("run", len(db.Runs)), Kind: "import", StartedAt: now()}
	for _, item := range items {
		a := item
		if a.ID == "" {
			a.ID = newID("art", len(db.Articles))
		}
		a.CreatedAt = now()
		before := tagIDs(a.Tags)
		a.Tags = mergeTags(a.Tags, model.Suggest(db, &a), db)
		db.Articles = append(db.Articles, a)
		run.Diffs = append(run.Diffs, TagDiff{
			ArticleID: a.ID, Title: a.Title,
			Added: diffIDs(tagIDs(a.Tags), before),
		})
	}
	db.Runs = append(db.Runs, run)
	return run
}

// PreviewMigration 根据旧->新标签映射，列出受影响文章，生成迁移记录（未应用）。
func PreviewMigration(db *DB, mapping map[string]string) (Migration, error) {
	for oldID, newID := range mapping {
		if findTag(db, oldID) == nil {
			return Migration{}, fmt.Errorf("旧标签不存在: %s", oldID)
		}
		if findTag(db, newID) == nil {
			return Migration{}, fmt.Errorf("新标签不存在: %s", newID)
		}
	}
	m := Migration{ID: newID("mig", len(db.Migrations)), Mapping: mapping, CreatedAt: now()}
	for _, a := range db.Articles {
		for _, t := range a.Tags {
			if _, ok := mapping[t.TagID]; ok {
				m.Affected = append(m.Affected, a.ID)
				break
			}
		}
	}
	sort.Strings(m.Affected)
	db.Migrations = append(db.Migrations, m)
	return m, nil
}

// ApplyMigration 应用迁移：auto 标签按映射改写；人工标签不改动（避免覆盖人工）。
func ApplyMigration(db *DB, id string) error {
	var mig *Migration
	for i := range db.Migrations {
		if db.Migrations[i].ID == id {
			mig = &db.Migrations[i]
		}
	}
	if mig == nil {
		return errNotFound
	}
	if mig.Applied {
		return fmt.Errorf("迁移已应用")
	}
	for _, artID := range mig.Affected {
		a := findArticle(db, artID)
		if a == nil {
			continue
		}
		has := map[string]bool{}
		for _, t := range a.Tags {
			has[t.TagID] = true
		}
		for j, t := range a.Tags {
			newID, ok := mig.Mapping[t.TagID]
			if !ok || t.Origin == "manual" {
				continue // 人工标签不迁移
			}
			if has[newID] {
				a.Tags[j].TagID = "" // 目标已存在，丢弃旧标签
			} else {
				a.Tags[j].TagID = newID
				has[newID] = true
			}
		}
		var cleaned []ArticleTag
		for _, t := range a.Tags {
			if t.TagID != "" {
				cleaned = append(cleaned, t)
			}
		}
		a.Tags = cleaned
	}
	mig.Applied = true
	return nil
}

func tagIDs(tags []ArticleTag) []string {
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		out = append(out, t.TagID)
	}
	sort.Strings(out)
	return out
}

func diffIDs(a, b []string) []string {
	inB := map[string]bool{}
	for _, x := range b {
		inB[x] = true
	}
	var out []string
	for _, x := range a {
		if !inB[x] {
			out = append(out, x)
		}
	}
	return out
}

func allConfirmed(tags []ArticleTag) bool {
	if len(tags) == 0 {
		return false
	}
	for _, t := range tags {
		if !t.Confirmed && t.Origin != "manual" {
			return false
		}
	}
	return true
}

// Rerun 重跑：只更新「未确认」的 auto 标签；人工标签与已确认标签不动。
// 每篇文章的差异（新增/移除/跳过）记录到一次新的 Run 中。
func Rerun(db *DB) Run {
	run := Run{ID: newID("run", len(db.Runs)), Kind: "rerun", StartedAt: now()}
	for i := range db.Articles {
		a := &db.Articles[i]
		var kept []ArticleTag
		for _, t := range a.Tags {
			if t.Origin == "manual" || t.Confirmed {
				kept = append(kept, t) // 人工/已确认：保留
			}
		}
		if len(kept) == len(a.Tags) && allConfirmed(a.Tags) {
			run.Diffs = append(run.Diffs, TagDiff{ArticleID: a.ID, Title: a.Title, Skipped: true})
			continue
		}
		before := tagIDs(a.Tags)
		merged := mergeTags(kept, model.Suggest(db, a), db)
		a.Tags = merged
		after := tagIDs(merged)
		run.Diffs = append(run.Diffs, TagDiff{
			ArticleID: a.ID, Title: a.Title,
			Added:   diffIDs(after, before),
			Removed: diffIDs(before, after),
		})
	}
	db.Runs = append(db.Runs, run)
	return run
}

package main

import "testing"

func seedDB() *DB {
	return &DB{Tags: []Tag{
		{ID: "tag-1", Name: "机器学习", Dimension: DimTheme, Synonyms: []string{"ML", "machine learning"}},
		{ID: "tag-2", Name: "工程师", Dimension: DimObject},
		{ID: "tag-3", Name: "内部Wiki", Dimension: DimSource, Synonyms: []string{"wiki"}},
	}}
}

func TestImportMergesSynonyms(t *testing.T) {
	db := seedDB()
	run := ImportArticles(db, []Article{
		{Title: "ML 入门", Content: "machine learning 基础，面向工程师", Source: "wiki"},
	})
	a := db.Articles[0]
	if len(a.Tags) != 3 {
		t.Fatalf("期望 3 个归并后的标签，得到 %d: %+v", len(a.Tags), a.Tags)
	}
	for _, tag := range a.Tags {
		if tag.Origin != "auto" || tag.Confirmed {
			t.Fatalf("导入标签应为 auto 未确认: %+v", tag)
		}
	}
	if len(run.Diffs) != 1 || len(run.Diffs[0].Added) != 3 {
		t.Fatalf("运行差异记录不正确: %+v", run.Diffs)
	}
}

func TestRerunKeepsManualAndConfirmed(t *testing.T) {
	db := seedDB()
	ImportArticles(db, []Article{{Title: "ML 进阶", Content: "机器学习", Source: "wiki"}})
	a := &db.Articles[0]
	// 人工加一个标签，并确认一个 auto 标签
	a.Tags = append(a.Tags, ArticleTag{TagID: "tag-2", Origin: "manual", Confirmed: true})
	a.Tags[0].Confirmed = true
	// 改内容使模型不再命中 tag-1 的同义词
	a.Title = "新标题"
	a.Content = "无关内容"
	a.Source = "wiki"
	run := Rerun(db)
	var hasManual, hasConfirmed bool
	for _, tag := range a.Tags {
		if tag.TagID == "tag-2" && tag.Origin == "manual" {
			hasManual = true
		}
		if tag.TagID == "tag-1" && tag.Confirmed {
			hasConfirmed = true
		}
	}
	if !hasManual || !hasConfirmed {
		t.Fatalf("重跑覆盖了人工/已确认标签: %+v", a.Tags)
	}
	// 未确认的 auto 标签 tag-3 仍命中 wiki，应保留；差异应被记录
	if len(run.Diffs) != 1 {
		t.Fatalf("应记录每篇文章差异: %+v", run.Diffs)
	}
}

func TestRerunSkipsFullyConfirmed(t *testing.T) {
	db := seedDB()
	ImportArticles(db, []Article{{Title: "ML", Content: "机器学习", Source: "wiki"}})
	for i := range db.Articles[0].Tags {
		db.Articles[0].Tags[i].Confirmed = true
	}
	run := Rerun(db)
	if !run.Diffs[0].Skipped {
		t.Fatalf("全部确认的文章应跳过: %+v", run.Diffs[0])
	}
}

func TestMigrationPreviewAndApply(t *testing.T) {
	db := seedDB()
	db.Tags = append(db.Tags, Tag{ID: "tag-9", Name: "AI", Dimension: DimTheme})
	ImportArticles(db, []Article{
		{Title: "ML 一", Content: "机器学习", Source: "wiki"},
		{Title: "ML 二", Content: "机器学习", Source: "wiki"},
	})
	// 第二篇文章的 tag-1 改为人工，验证迁移不动人工标签
	db.Articles[1].Tags[0].Origin = "manual"
	m, err := PreviewMigration(db, map[string]string{"tag-1": "tag-9"})
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Affected) != 2 {
		t.Fatalf("受影响文章应为 2 篇: %+v", m.Affected)
	}
	if err := ApplyMigration(db, m.ID); err != nil {
		t.Fatal(err)
	}
	a0, a1 := db.Articles[0], db.Articles[1]
	if a0.Tags[0].TagID != "tag-9" {
		t.Fatalf("auto 标签应被迁移: %+v", a0.Tags)
	}
	if a1.Tags[0].TagID != "tag-1" || a1.Tags[0].Origin != "manual" {
		t.Fatalf("人工标签不应被迁移: %+v", a1.Tags)
	}
	if err := ApplyMigration(db, m.ID); err == nil {
		t.Fatal("重复应用应报错")
	}
}

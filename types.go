package main

import "time"

// 标签维度：主题 / 对象 / 来源
const (
	DimTheme  = "theme"
	DimObject = "object"
	DimSource = "source"
)

// Tag 标签体系中的一个规范标签，由管理员维护。
type Tag struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Dimension string   `json:"dimension"` // theme | object | source
	Synonyms  []string `json:"synonyms"`  // 同义词，归并到本标签
	CreatedAt string   `json:"createdAt"`
}

// ArticleTag 文章上的标签实例。
type ArticleTag struct {
	TagID     string `json:"tagId"`
	Origin    string `json:"origin"`    // auto | manual
	Confirmed bool   `json:"confirmed"` // 人工确认后重跑不再改动
}

// Article 一份资料。
type Article struct {
	ID        string       `json:"id"`
	Title     string       `json:"title"`
	Content   string       `json:"content"`
	Source    string       `json:"source"`
	Tags      []ArticleTag `json:"tags"`
	CreatedAt string       `json:"createdAt"`
}

// TagDiff 一次运行中某篇文章的标签差异。
type TagDiff struct {
	ArticleID string   `json:"articleId"`
	Title     string   `json:"title"`
	Added     []string `json:"added"`   // tagID
	Removed   []string `json:"removed"` // tagID
	Skipped   bool     `json:"skipped"` // 已确认，未改动
}

// Run 一次打标签运行（批量导入或重跑）的记录。
type Run struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"` // import | rerun
	StartedAt string    `json:"startedAt"`
	Diffs     []TagDiff `json:"diffs"`
}

// Migration 旧标签迁移：映射 + 受影响文章。
type Migration struct {
	ID        string            `json:"id"`
	Mapping   map[string]string `json:"mapping"`  // oldTagID -> newTagID
	Affected  []string          `json:"affected"` // 受影响文章 ID
	Applied   bool              `json:"applied"`
	CreatedAt string            `json:"createdAt"`
}

// DB 持久化到单个 JSON 文件的整体数据。
type DB struct {
	Tags       []Tag       `json:"tags"`
	Articles   []Article   `json:"articles"`
	Runs       []Run       `json:"runs"`
	Migrations []Migration `json:"migrations"`
}

func now() string { return time.Now().Format(time.RFC3339) }

package domain

import "time"

// Point 是一篇笔记中可被合并的最小观点单元。
type Point struct {
	ID      string `json:"id"`
	Content string `json:"content"`
}

// Note 是原始研究笔记。合并流程只读取 Note，永不修改或覆盖它。
type Note struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Author    string    `json:"author"`
	Tags      []string  `json:"tags"`
	Content   string    `json:"content"`
	Points    []Point   `json:"points"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// SourcePoint 记录合并稿中某个观点片段的原始出处。
type SourcePoint struct {
	NoteID    string `json:"noteId"`
	NoteTitle string `json:"noteTitle"`
	PointID   string `json:"pointId"`
	Content   string `json:"content"`
}

// Paragraph 是合并稿中的段落，由一个或多个来源观点组成。
type Paragraph struct {
	ID        string        `json:"id"`
	Text      string        `json:"text"`
	Sources   []SourcePoint `json:"sources"`
	Accepted  bool          `json:"accepted"`
	Deleted   bool          `json:"deleted"`
	CreatedAt time.Time     `json:"createdAt"`
	UpdatedAt time.Time     `json:"updatedAt"`
}

// Theme 是合并稿中的主题分组。
type Theme struct {
	ID         string      `json:"id"`
	Name       string      `json:"name"`
	Keywords   []string    `json:"keywords"`
	Paragraphs []Paragraph `json:"paragraphs"`
	CreatedAt  time.Time   `json:"createdAt"`
	UpdatedAt  time.Time   `json:"updatedAt"`
}

// MergeVersion 是某次保存时合并稿的不可变快照。
type MergeVersion struct {
	Version   int       `json:"version"`
	Label     string    `json:"label"`
	Summary   string    `json:"summary"`
	Themes    []Theme   `json:"themes"`
	CreatedAt time.Time `json:"createdAt"`
}

// Merge 是一次多笔记合并任务及其工作稿。
type Merge struct {
	ID             string         `json:"id"`
	Title          string         `json:"title"`
	SourceNoteIDs  []string       `json:"sourceNoteIds"`
	ModelName      string         `json:"modelName"`
	Status         string         `json:"status"`
	Themes         []Theme        `json:"themes"`
	Versions       []MergeVersion `json:"versions"`
	CurrentVersion int            `json:"currentVersion"`
	CreatedAt      time.Time      `json:"createdAt"`
	UpdatedAt      time.Time      `json:"updatedAt"`
}

const (
	StatusDraft     = "draft"
	StatusFinalized = "finalized"
)

// DB 是 JSON 文件持久化的整体结构。
type DB struct {
	Notes  []Note  `json:"notes"`
	Merges []Merge `json:"merges"`
	Seq    int64   `json:"seq"`
}

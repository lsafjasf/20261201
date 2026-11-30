package store

import "time"

// Clause 是制度文本拆分后的单条条款。
type Clause struct {
	Number string `json:"number"` // 条号，如 第一条 / 第3条；无条号时为空
	Index  int    `json:"index"`  // 在原文中的顺序，从 0 开始
	Text   string `json:"text"`   // 完整条款文本（含条号）
}

// Document 是一份制度文本。
type Document struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Source    string    `json:"source,omitempty"` // upload | sample
	Content   string    `json:"content"`          // 原始文本
	Preamble  string    `json:"preamble,omitempty"`
	Clauses   []Clause  `json:"clauses"`
	CreatedAt time.Time `json:"createdAt"`
}

type ChangeType string

const (
	ChangeSame     ChangeType = "same"
	ChangeAdded    ChangeType = "added"
	ChangeDeleted  ChangeType = "deleted"
	ChangeModified ChangeType = "modified"
	ChangeMoved    ChangeType = "moved"
)

// DiffPair 是按展示顺序排列的一组对照结果。
type DiffPair struct {
	Type     ChangeType `json:"type"`
	GroupID  int        `json:"groupId"` // 变化分组编号，-1 表示未分组（相同条款）
	OldIndex int        `json:"oldIndex"`
	NewIndex int        `json:"newIndex"`
	Old      *Clause    `json:"old,omitempty"`
	New      *Clause    `json:"new,omitempty"`
	OldSegs  []Segment  `json:"oldSegs,omitempty"` // 表述变化的字符级对照
	NewSegs  []Segment  `json:"newSegs,omitempty"`
}

// Segment 是字符级差异片段，Equal 表示未变化。
type Segment struct {
	Text  string `json:"text"`
	Equal bool   `json:"equal"`
}

// Group 是连续变化条款组成的说明分组。
type Group struct {
	ID          int        `json:"id"`
	Type        ChangeType `json:"type"`
	Title       string     `json:"title"`
	Summary     string     `json:"summary"`
	Explanation string     `json:"explanation"`
	ExplainedAt time.Time  `json:"explainedAt"`
	Source      string     `json:"source"` // mock | model
	PairIndex   []int      `json:"pairIndex"`
}

// Comparison 是一次完整的对照结果。
type Comparison struct {
	ID        string     `json:"id"`
	OldDocID  string     `json:"oldDocId"`
	NewDocID  string     `json:"newDocId"`
	OldTitle  string     `json:"oldTitle"`
	NewTitle  string     `json:"newTitle"`
	Pairs     []DiffPair `json:"pairs"`
	Groups    []Group    `json:"groups"`
	Stats     Stats      `json:"stats"`
	CreatedAt time.Time  `json:"createdAt"`
}

// Stats 汇总四类变化的数量。
type Stats struct {
	Same     int `json:"same"`
	Added    int `json:"added"`
	Deleted  int `json:"deleted"`
	Modified int `json:"modified"`
	Moved    int `json:"moved"`
}

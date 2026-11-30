package main

import "time"

// ActionItem 是一条会议行动项。ID 为稳定标识，跨提取版本保持不变。
type ActionItem struct {
	ID       string   `json:"id"`
	Text     string   `json:"text"`
	Assignee string   `json:"assignee"`
	DueDate  string   `json:"dueDate"`
	Sources  []int    `json:"sources"` // 转写稿行号（从 1 开始），合并重复项时保留全部来源
	Removed  bool     `json:"removed"` // 最近一次提取中已删除
	// 人工确认标记：已确认的字段不能被提取结果静默覆盖
	AssigneeConfirmed bool      `json:"assigneeConfirmed"`
	DueConfirmed      bool      `json:"dueConfirmed"`
	CreatedAt         time.Time `json:"createdAt"`
	UpdatedAt         time.Time `json:"updatedAt"`
}

// ExtractedItem 是 mock 模型单次提取出的原始条目。
type ExtractedItem struct {
	Key      string `json:"key"` // 规范化文本键，用于生成稳定 ID
	Text     string `json:"text"`
	Assignee string `json:"assignee"`
	DueDate  string `json:"dueDate"`
	Line     int    `json:"line"`
}

// FieldChange 描述一次提取对某字段的修改。
type FieldChange struct {
	Field string `json:"field"` // text / assignee / dueDate
	Old   string `json:"old"`
	New   string `json:"new"`
}

// PendingConflict 是进入待确认列表的冲突修改：
// 提取结果试图覆盖人工已确认的负责人或截止日期。
type PendingConflict struct {
	ID        string    `json:"id"`
	ItemID    string    `json:"itemId"`
	ItemText  string    `json:"itemText"`
	Field     string    `json:"field"` // assignee / dueDate
	Current   string    `json:"current"`
	Incoming  string    `json:"incoming"`
	VersionID int       `json:"versionId"`
	CreatedAt time.Time `json:"createdAt"`
	Resolved  bool      `json:"resolved"`
	Accepted  bool      `json:"accepted"`
}

// Diff 是一次提取相对上一版本的变化，新增、删除、改写分开记录。
type Diff struct {
	Added     []ActionItem `json:"added"`
	Deleted   []ActionItem `json:"deleted"`
	Rewritten []Rewrite    `json:"rewritten"`
}

// Rewrite 记录同一稳定 ID 下文本或字段被改写的前后对照。
type Rewrite struct {
	ItemID  string        `json:"itemId"`
	Changes []FieldChange `json:"changes"`
}

// Version 是每次提取保存的快照。
type Version struct {
	ID        int         `json:"id"`
	CreatedAt time.Time   `json:"createdAt"`
	Diff      Diff        `json:"diff"`
	Items     []ActionItem `json:"items"` // 应用提取后的全量快照
	Conflicts int         `json:"conflicts"`
}

// Store 是持久化在 JSON 文件中的全部状态。
type Store struct {
	Items     []ActionItem     `json:"items"`
	Versions  []Version        `json:"versions"`
	Pending   []PendingConflict `json:"pending"`
	NextVerID int              `json:"nextVersionId"`
}

package main

import "time"

// SourceKind 区分决策依据的来源类型。
type SourceKind string

const (
	SourceMeeting SourceKind = "meeting"
	SourceTask    SourceKind = "task"
)

// Source 是一场会议或一项任务，是决策关系的原始材料。
type Source struct {
	ID      string     `json:"id"`
	Kind    SourceKind `json:"kind"`
	Title   string     `json:"title"`
	Date    string     `json:"date"` // 可为空，表示来源本身缺失日期
	Content string     `json:"content"`
}

// EventKind 是决策生命周期中的关系类型：提出、决定、调整、废止。
type EventKind string

const (
	EventProposed EventKind = "proposed"
	EventDecided  EventKind = "decided"
	EventAdjusted EventKind = "adjusted"
	EventRepealed EventKind = "repealed"
)

// DateClaim 记录某一来源对事件日期的主张；冲突时多条并列保留。
type DateClaim struct {
	Date     string `json:"date"`
	SourceID string `json:"sourceId"`
	Note     string `json:"note,omitempty"`
}

// DecisionEvent 是某个决策的一次生命周期事件。
type DecisionEvent struct {
	ID         string      `json:"id"`
	DecisionID string      `json:"decisionId"`
	Kind       EventKind   `json:"kind"`
	Summary    string      `json:"summary"`
	SourceID   string      `json:"sourceId"`
	Claims     []DateClaim `json:"claims"`               // 并列的日期主张
	DateConf   bool        `json:"dateConflict"`         // 多个来源日期冲突
	Missing    bool        `json:"missingDate"`          // 无任何日期来源
	Order      int         `json:"order"`                // 时间线排序，可被用户修复
	Supersedes string      `json:"supersedes,omitempty"` // 本事件覆盖的旧决定事件 ID
}

// Decision 是一个决策主题及其完整沿革。
type Decision struct {
	ID        string   `json:"id"`
	Topic     string   `json:"topic"`
	EventIDs  []string `json:"eventIds"`  // 沿革链，含被覆盖的旧结论
	CurrentID string   `json:"currentId"` // 当前生效事件
	Repealed  bool     `json:"repealed"`
}

// Rationale 是用户为决策保存的依据。
type Rationale struct {
	ID         string    `json:"id"`
	DecisionID string    `json:"decisionId"`
	Text       string    `json:"text"`
	CreatedAt  time.Time `json:"createdAt"`
}

// Adjustment 是一次可恢复的用户调整（排序修复、依据增删、日期裁定）。
type Adjustment struct {
	ID        string    `json:"id"`
	Type      string    `json:"type"` // reorder | rationale_add | rationale_remove | date_resolve
	TargetID  string    `json:"targetId"`
	Note      string    `json:"note"`
	Prev      any       `json:"prev"` // 恢复所需的调整前状态
	Reverted  bool      `json:"reverted"`
	CreatedAt time.Time `json:"createdAt"`
}

// Store 是持久化到 JSON 文件的全部状态。
type Store struct {
	Sources     []Source        `json:"sources"`
	Decisions   []Decision      `json:"decisions"`
	Events      []DecisionEvent `json:"events"`
	Rationales  []Rationale     `json:"rationales"`
	Adjustments []Adjustment    `json:"adjustments"`
	NextOrder   int             `json:"nextOrder"`
}

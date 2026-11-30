package models

import "time"

// Customer 客户。
type Customer struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Company   string    `json:"company"`
	Stage     string    `json:"stage"`
	Status    string    `json:"status"`
	Owner     string    `json:"owner"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Communication 沟通记录。
type Communication struct {
	ID         string    `json:"id"`
	CustomerID string    `json:"customerId"`
	Channel    string    `json:"channel"`
	Summary    string    `json:"summary"`
	At         time.Time `json:"at"`
}

// CalendarEvent 日历占用（团队公共日历的 mock 数据）。
type CalendarEvent struct {
	ID    string    `json:"id"`
	Title string    `json:"title"`
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

// Basis 候选动作的生成依据。
type Basis struct {
	Type   string `json:"type"`
	Detail string `json:"detail"`
	RefID  string `json:"refId,omitempty"`
	At     string `json:"at,omitempty"`
}

// Suggestion 候选动作。
type Suggestion struct {
	ID            string    `json:"id"`
	CustomerID    string    `json:"customerId"`
	Type          string    `json:"type"`
	Title         string    `json:"title"`
	Reason        string    `json:"reason"`
	Basis         []Basis   `json:"basis"`
	Status        string    `json:"status"`
	Conflict      bool      `json:"conflict"`
	Conflicts     []string  `json:"conflicts,omitempty"`
	DismissReason string    `json:"dismissReason,omitempty"`
	CreatedAt     time.Time `json:"createdAt"`
}

// Task 由候选动作创建（或手工创建）的待办任务。
type Task struct {
	ID           string     `json:"id"`
	CustomerID   string     `json:"customerId"`
	SuggestionID string     `json:"suggestionId,omitempty"`
	Type         string     `json:"type"`
	Title        string     `json:"title"`
	Status       string     `json:"status"`
	Reason       string     `json:"reason,omitempty"`
	Basis        []Basis    `json:"basis"`
	ScheduledAt  *time.Time `json:"scheduledAt,omitempty"`
	CreatedAt    time.Time  `json:"createdAt"`
	UpdatedAt    time.Time  `json:"updatedAt"`
}

// StatusChange 客户状态变更历史。
type StatusChange struct {
	CustomerID string    `json:"customerId"`
	From       string    `json:"from"`
	To         string    `json:"to"`
	At         time.Time `json:"at"`
}

// StoreData 持久化到 data/store.json 的完整数据。
type StoreData struct {
	Customers      []Customer      `json:"customers"`
	Communications []Communication `json:"communications"`
	CalendarEvents []CalendarEvent `json:"calendarEvents"`
	Suggestions    []Suggestion    `json:"suggestions"`
	Tasks          []Task          `json:"tasks"`
	StatusChanges  []StatusChange  `json:"statusChanges"`
}

// 状态常量。
const (
	SuggestionPending   = "pending"
	SuggestionAccepted  = "accepted"
	SuggestionDismissed = "dismissed"

	TaskNotStarted = "not_started"
	TaskInProgress = "in_progress"
	TaskDone       = "done"
	TaskCanceled   = "canceled"

	StatusActive    = "active"
	StatusPaused    = "paused"
	StatusChurned   = "churned"
	StatusConverted = "converted"
)

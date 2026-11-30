package model

import "time"

// TaskType enumerates the kinds of calendar work items.
type TaskType string

const (
	TypeAsset      TaskType = "asset"      // 素材
	TypeApproval   TaskType = "approval"   // 审批
	TypeCampaign   TaskType = "campaign"   // 活动节点
	TypePublishing TaskType = "publishing" // 发布
)

// Status enumerates task lifecycle states.
type Status string

const (
	StatusPlanned    Status = "planned"
	StatusInProgress Status = "in_progress"
	StatusDelayed    Status = "delayed"
	StatusDone       Status = "done"
)

// Date layout used everywhere in JSON payloads and storage.
const DateLayout = "2006-01-02"

// Task is a single work item on the content calendar.
//
// PlannedDate is the current plan. OriginalDate is the plan the task had
// before the first cross-week reschedule, so the original schedule is never
// lost. LockedDate being non-empty means a human pinned the date and the
// propagation engine must only suggest, never overwrite it.
type Task struct {
	ID           string    `json:"id"`
	Title        string    `json:"title"`
	Type         TaskType  `json:"type"`
	Status       Status    `json:"status"`
	Activity     string    `json:"activity"`
	Owner        string    `json:"owner,omitempty"`
	Channel      string    `json:"channel,omitempty"`
	PlannedDate  string    `json:"plannedDate"`
	OriginalDate string    `json:"originalDate"`
	LockedDate   string    `json:"lockedDate,omitempty"`
	Dependencies []string  `json:"dependencies"`
	Tags         []string  `json:"tags,omitempty"`
	Note         string    `json:"note,omitempty"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

// IsLocked reports whether a human has pinned the task's date.
func (t *Task) IsLocked() bool {
	return t.LockedDate != ""
}

// EffectiveDate returns the date the propagation engine treats as current.
func (t *Task) EffectiveDate() string {
	if t.LockedDate != "" {
		return t.LockedDate
	}
	return t.PlannedDate
}

// SuggestedChange describes a propagation result for one downstream task.
type SuggestedChange struct {
	TaskID        string   `json:"taskId"`
	Title         string   `json:"title"`
	CurrentDate   string   `json:"currentDate"`
	SuggestedDate string   `json:"suggestedDate"`
	EarliestDate  string   `json:"earliestDate"`
	Reason        string   `json:"reason"`
	Blocking      []string `json:"blocking"`
	Locked        bool     `json:"locked"`
	CrossWeek     bool     `json:"crossWeek"`
	Conflict      bool     `json:"conflict"`
}

// RescheduleResult is the full output of a propagation run.
type RescheduleResult struct {
	TriggerTaskID string            `json:"triggerTaskId"`
	Changes       []SuggestedChange `json:"changes"`
	Blocked       []SuggestedChange `json:"blocked"`
	Applied       []string          `json:"applied"`
}

// DependencyEdge is an export-friendly flattened dependency record.
type DependencyEdge struct {
	FromID    string   `json:"fromId"`
	FromTitle string   `json:"fromTitle"`
	FromType  TaskType `json:"fromType"`
	FromDate  string   `json:"fromDate"`
	ToID      string   `json:"toId"`
	ToTitle   string   `json:"toTitle"`
	ToType    TaskType `json:"toType"`
	ToDate    string   `json:"toDate"`
	ToLocked  bool     `json:"toLocked"`
	Activity  string   `json:"activity"`
}

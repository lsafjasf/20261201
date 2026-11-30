package review

import "time"

type Status string

const (
	StatusQueued     Status = "queued"
	StatusProcessing Status = "processing"
	StatusCompleted  Status = "completed"
	StatusFailed     Status = "failed"
)

type Decision string

const (
	DecisionPending  Decision = "pending"
	DecisionAccepted Decision = "accepted"
	DecisionIgnored  Decision = "ignored"
)

type Task struct {
	ID          string     `json:"id"`
	Repository  string     `json:"repository"`
	Branch      string     `json:"branch"`
	Baseline    string     `json:"baseline"`
	Status      Status     `json:"status"`
	Findings    []Finding  `json:"findings"`
	Error       string     `json:"error,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
	StartedAt   *time.Time `json:"startedAt,omitempty"`
	CompletedAt *time.Time `json:"completedAt,omitempty"`
}

type Finding struct {
	ID          string     `json:"id"`
	File        string     `json:"file"`
	Line        int        `json:"line"`
	Severity    string     `json:"severity"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Suggestion  string     `json:"suggestion"`
	Decision    Decision   `json:"decision"`
	DecidedAt   *time.Time `json:"decidedAt,omitempty"`
}

type CreateTaskInput struct {
	Repository string `json:"repository"`
	Branch     string `json:"branch"`
	Baseline   string `json:"baseline"`
}

type Summary struct {
	Pending  int `json:"pending"`
	Accepted int `json:"accepted"`
	Ignored  int `json:"ignored"`
}

func (t Task) Summary() Summary {
	var summary Summary
	for _, finding := range t.Findings {
		switch finding.Decision {
		case DecisionAccepted:
			summary.Accepted++
		case DecisionIgnored:
			summary.Ignored++
		default:
			summary.Pending++
		}
	}
	return summary
}

func cloneTask(task Task) Task {
	copy := task
	copy.Findings = make([]Finding, len(task.Findings))
	for i, finding := range task.Findings {
		copy.Findings[i] = finding
		if finding.DecidedAt != nil {
			decidedAt := *finding.DecidedAt
			copy.Findings[i].DecidedAt = &decidedAt
		}
	}
	if task.StartedAt != nil {
		startedAt := *task.StartedAt
		copy.StartedAt = &startedAt
	}
	if task.CompletedAt != nil {
		completedAt := *task.CompletedAt
		copy.CompletedAt = &completedAt
	}
	return copy
}

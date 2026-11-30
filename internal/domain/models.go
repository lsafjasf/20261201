package domain

import "time"

const (
	StatusNew          = "new"
	StatusAssigned     = "assigned"
	StatusInProgress   = "in_progress"
	StatusWaiting      = "waiting_customer"
	StatusResolved     = "resolved"
	StatusClosed       = "closed"
	StatusReopened     = "reopened"
	QueueOpen          = "open"
	QueuePaused        = "paused"
	ModeAuto           = "auto"
	ModeManual         = "manual"
	RecordSucceeded    = "succeeded"
	RecordRolledBack   = "rolled_back"
	RecordPending      = "pending"
	AssessmentReady    = "ready"
	AssessmentBlocked  = "blocked"
	AssessmentAssigned = "assigned"
)

type Queue struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Channel  string `json:"channel"`
	Capacity int    `json:"capacity"`
	Load     int    `json:"load"`
	Status   string `json:"status"`
}

type Team struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	ShortName string   `json:"shortName"`
	Accent    string   `json:"accent"`
	Skills    []string `json:"skills"`
	Queues    []Queue  `json:"queues"`
}

type Assignment struct {
	Mode       string    `json:"mode"`
	AssignedBy string    `json:"assignedBy"`
	Reason     string    `json:"reason"`
	AssignedAt time.Time `json:"assignedAt"`
}

type Ticket struct {
	ID               string      `json:"id"`
	Subject          string      `json:"subject"`
	Description      string      `json:"description"`
	Customer         string      `json:"customer"`
	CustomerTier     string      `json:"customerTier"`
	Channel          string      `json:"channel"`
	Priority         string      `json:"priority"`
	Status           string      `json:"status"`
	RequiredSkills   []string    `json:"requiredSkills"`
	AssignedTeamID   string      `json:"assignedTeamId,omitempty"`
	AssignedQueueID  string      `json:"assignedQueueId,omitempty"`
	Assignment       *Assignment `json:"assignment,omitempty"`
	CreatedAt        time.Time   `json:"createdAt"`
	UpdatedAt        time.Time   `json:"updatedAt"`
	Version          int         `json:"version"`
	LastAssessment   *Assessment `json:"lastAssessment,omitempty"`
	RevalidationNote string      `json:"revalidationNote,omitempty"`
}

func (t Ticket) IsActive() bool {
	switch t.Status {
	case StatusNew, StatusAssigned, StatusInProgress, StatusWaiting, StatusReopened:
		return true
	default:
		return false
	}
}

func (t Ticket) HoldsQueueSlot() bool {
	return t.AssignedQueueID != "" && t.Status != StatusResolved && t.Status != StatusClosed
}

type Candidate struct {
	TeamID        string   `json:"teamId"`
	TeamName      string   `json:"teamName"`
	TeamShortName string   `json:"teamShortName"`
	Accent        string   `json:"accent"`
	QueueID       string   `json:"queueId"`
	QueueName     string   `json:"queueName"`
	Channel       string   `json:"channel"`
	QueueStatus   string   `json:"queueStatus"`
	Capacity      int      `json:"capacity"`
	Load          int      `json:"load"`
	Headroom      int      `json:"headroom"`
	LoadPercent   int      `json:"loadPercent"`
	SkillCoverage int      `json:"skillCoverage"`
	MatchedSkills []string `json:"matchedSkills"`
	MissingSkills []string `json:"missingSkills"`
	SkillScore    int      `json:"skillScore"`
	CapacityScore int      `json:"capacityScore"`
	LoadScore     int      `json:"loadScore"`
	Score         int      `json:"score"`
	Eligible      bool     `json:"eligible"`
	Recommended   bool     `json:"recommended"`
	IsCurrent     bool     `json:"isCurrent"`
	Reasons       []string `json:"reasons"`
	Conflicts     []string `json:"conflicts"`
}

type Assessment struct {
	Status        string      `json:"status"`
	Message       string      `json:"message"`
	GeneratedAt   time.Time   `json:"generatedAt"`
	Candidates    []Candidate `json:"candidates"`
	SelectedTeam  string      `json:"selectedTeamId,omitempty"`
	SelectedQueue string      `json:"selectedQueueId,omitempty"`
}

type TicketSnapshot struct {
	Status          string      `json:"status"`
	AssignedTeamID  string      `json:"assignedTeamId"`
	AssignedQueueID string      `json:"assignedQueueId"`
	Assignment      *Assignment `json:"assignment"`
	UpdatedAt       time.Time   `json:"updatedAt"`
	Version         int         `json:"version"`
}

type AssignmentRecord struct {
	ID            string         `json:"id"`
	TicketID      string         `json:"ticketId"`
	FromTeamID    string         `json:"fromTeamId,omitempty"`
	FromQueueID   string         `json:"fromQueueId,omitempty"`
	ToTeamID      string         `json:"toTeamId"`
	ToQueueID     string         `json:"toQueueId"`
	Mode          string         `json:"mode"`
	Reason        string         `json:"reason"`
	Status        string         `json:"status"`
	FailureReason string         `json:"failureReason,omitempty"`
	Original      TicketSnapshot `json:"original"`
	CreatedAt     time.Time      `json:"createdAt"`
	RolledBackAt  *time.Time     `json:"rolledBackAt,omitempty"`
}

type AuditEvent struct {
	ID       string    `json:"id"`
	TicketID string    `json:"ticketId"`
	Kind     string    `json:"kind"`
	Summary  string    `json:"summary"`
	Detail   string    `json:"detail,omitempty"`
	At       time.Time `json:"at"`
}

type History struct {
	Assignments []AssignmentRecord `json:"assignments"`
	Events      []AuditEvent       `json:"events"`
}

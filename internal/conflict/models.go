package conflict

import "time"

const (
	StatusPending       = "pending"
	StatusConfirmed     = "confirmed"
	StatusMerged        = "merged"
	StatusFalsePositive = "false_positive"
	StatusReopened      = "reopened"
)

type DocumentVersion struct {
	Number     int    `json:"number"`
	Topic      string `json:"topic"`
	Text       string `json:"text"`
	UpdatedAt  string `json:"updatedAt"`
	ChangeNote string `json:"changeNote,omitempty"`
}

type Document struct {
	ID             string            `json:"id"`
	Title          string            `json:"title"`
	Source         string            `json:"source"`
	Owner          string            `json:"owner"`
	Authority      int               `json:"authority"`
	AuthorityLabel string            `json:"authorityLabel"`
	Topic          string            `json:"topic"`
	Text           string            `json:"text"`
	CurrentVersion int               `json:"currentVersion"`
	UpdatedAt      string            `json:"updatedAt"`
	Versions       []DocumentVersion `json:"versions"`
}

type Claim struct {
	DocumentID     string `json:"documentId"`
	Title          string `json:"title"`
	Source         string `json:"source"`
	Owner          string `json:"owner"`
	Authority      int    `json:"authority"`
	AuthorityLabel string `json:"authorityLabel"`
	Version        int    `json:"version"`
	UpdatedAt      string `json:"updatedAt"`
	Topic          string `json:"topic"`
	Text           string `json:"text"`
}

type HistoryEvent struct {
	ID         string `json:"id"`
	At         string `json:"at"`
	Actor      string `json:"actor"`
	Action     string `json:"action"`
	Label      string `json:"label"`
	Detail     string `json:"detail,omitempty"`
	Note       string `json:"note,omitempty"`
	FromStatus string `json:"fromStatus,omitempty"`
	ToStatus   string `json:"toStatus,omitempty"`
}

type Conflict struct {
	ID            string         `json:"id"`
	PairKey       string         `json:"pairKey"`
	Topic         string         `json:"topic"`
	Status        string         `json:"status"`
	QueuePriority int            `json:"queuePriority"`
	Confidence    int            `json:"confidence"`
	ModelReason   string         `json:"modelReason"`
	Left          Claim          `json:"left"`
	Right         Claim          `json:"right"`
	OpenedAt      string         `json:"openedAt"`
	UpdatedAt     string         `json:"updatedAt"`
	History       []HistoryEvent `json:"history"`
}

type Database struct {
	SchemaVersion int        `json:"schemaVersion"`
	Documents     []Document `json:"documents"`
	Conflicts     []Conflict `json:"conflicts"`
}

type ModelInfo struct {
	Name      string `json:"name"`
	Mode      string `json:"mode"`
	Version   string `json:"version"`
	CheckedAt string `json:"checkedAt"`
}

type Stats struct {
	Active        int `json:"active"`
	Pending       int `json:"pending"`
	Reopened      int `json:"reopened"`
	Confirmed     int `json:"confirmed"`
	Merged        int `json:"merged"`
	FalsePositive int `json:"falsePositive"`
	Documents     int `json:"documents"`
	Versions      int `json:"versions"`
}

type Snapshot struct {
	Model          ModelInfo        `json:"model"`
	Stats          Stats            `json:"stats"`
	Conflicts      []Conflict       `json:"conflicts"`
	Documents      []Document       `json:"documents"`
	Activity       []Activity       `json:"activity"`
	AuthorityScale []AuthorityLevel `json:"authorityScale"`
	QueueBasis     string           `json:"queueBasis"`
	Disclaimer     string           `json:"disclaimer"`
}

type Activity struct {
	ConflictID string       `json:"conflictId"`
	Topic      string       `json:"topic"`
	Event      HistoryEvent `json:"event"`
}

type AuthorityLevel struct {
	Value int    `json:"value"`
	Label string `json:"label"`
}

type CheckResult struct {
	CheckedAt string `json:"checkedAt"`
	Pairs     int    `json:"pairs"`
	Created   int    `json:"created"`
	Updated   int    `json:"updated"`
	Reopened  int    `json:"reopened"`
}

type ActionRequest struct {
	Action string `json:"action"`
	Note   string `json:"note"`
	Actor  string `json:"actor"`
}

type DocumentUpdateRequest struct {
	Topic     string `json:"topic"`
	Text      string `json:"text"`
	Source    string `json:"source"`
	Authority int    `json:"authority"`
	Note      string `json:"note"`
}

type DocumentUpdateResult struct {
	Document Document    `json:"document"`
	Check    CheckResult `json:"check"`
}

func nowRFC3339(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

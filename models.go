package main

import "time"

const (
	fieldSummary    = "summary"
	fieldSuggestion = "suggestion"
	fieldReply      = "reply"
)

var fieldOrder = []string{fieldSummary, fieldSuggestion, fieldReply}

type Agent struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Initials string `json:"initials"`
	Role     string `json:"role"`
	Color    string `json:"color"`
}

type Customer struct {
	Name     string `json:"name"`
	Initials string `json:"initials"`
	Email    string `json:"email"`
	Tier     string `json:"tier"`
}

type Message struct {
	ID        string    `json:"id"`
	Author    string    `json:"author"`
	Role      string    `json:"role"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
}

type Source struct {
	Type  string `json:"type"`
	Label string `json:"label"`
	Model string `json:"model,omitempty"`
}

type FieldVersion struct {
	ID           string    `json:"id"`
	Field        string    `json:"field"`
	Number       int       `json:"number"`
	Value        string    `json:"value"`
	Source       Source    `json:"source"`
	Author       Agent     `json:"author"`
	CreatedAt    time.Time `json:"createdAt"`
	ChangeKind   string    `json:"changeKind"`
	BasedOn      string    `json:"basedOn,omitempty"`
	ConflictID   string    `json:"conflictId,omitempty"`
	RestoredFrom string    `json:"restoredFrom,omitempty"`
}

type FieldState struct {
	ActiveVersionID string          `json:"activeVersionId"`
	Versions        []*FieldVersion `json:"versions"`
}

type Conflict struct {
	ID                string     `json:"id"`
	Field             string     `json:"field"`
	BaseVersionID     string     `json:"baseVersionId"`
	ActiveVersionID   string     `json:"activeVersionId"`
	IncomingVersionID string     `json:"incomingVersionId"`
	Status            string     `json:"status"`
	CreatedBy         Agent      `json:"createdBy"`
	CreatedAt         time.Time  `json:"createdAt"`
	ResolvedVersionID string     `json:"resolvedVersionId,omitempty"`
	ResolvedBy        *Agent     `json:"resolvedBy,omitempty"`
	ResolvedAt        *time.Time `json:"resolvedAt,omitempty"`
}

type Draft struct {
	TicketID  string                 `json:"ticketId"`
	Revision  int64                  `json:"revision"`
	Fields    map[string]*FieldState `json:"fields"`
	Conflicts []*Conflict            `json:"conflicts"`
	UpdatedAt time.Time              `json:"updatedAt"`
}

type SnapshotField struct {
	Field         string    `json:"field"`
	VersionID     string    `json:"versionId"`
	VersionNumber int       `json:"versionNumber"`
	Value         string    `json:"value"`
	Source        Source    `json:"source"`
	Author        Agent     `json:"author"`
	CapturedAt    time.Time `json:"capturedAt"`
}

type Snapshot struct {
	ID            string                   `json:"id"`
	TicketID      string                   `json:"ticketId"`
	Status        string                   `json:"status"`
	Fields        map[string]SnapshotField `json:"fields"`
	CreatedBy     Agent                    `json:"createdBy"`
	CreatedAt     time.Time                `json:"createdAt"`
	SentAt        *time.Time               `json:"sentAt,omitempty"`
	Attempts      int                      `json:"attempts"`
	LastError     string                   `json:"lastError,omitempty"`
	TicketReplyID string                   `json:"ticketReplyId,omitempty"`
}

type TicketReply struct {
	ID         string    `json:"id"`
	SnapshotID string    `json:"snapshotId"`
	Summary    string    `json:"summary"`
	Suggestion string    `json:"suggestion"`
	Reply      string    `json:"reply"`
	Agent      Agent     `json:"agent"`
	CreatedAt  time.Time `json:"createdAt"`
}

type Ticket struct {
	ID        string        `json:"id"`
	Subject   string        `json:"subject"`
	Customer  Customer      `json:"customer"`
	Priority  string        `json:"priority"`
	Status    string        `json:"status"`
	Channel   string        `json:"channel"`
	CreatedAt time.Time     `json:"createdAt"`
	UpdatedAt time.Time     `json:"updatedAt"`
	Messages  []Message     `json:"messages"`
	Replies   []TicketReply `json:"replies"`
}

type MutationRecord struct {
	ID         string    `json:"id"`
	TicketID   string    `json:"ticketId"`
	Kind       string    `json:"kind"`
	SnapshotID string    `json:"snapshotId,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
}

type Data struct {
	SchemaVersion int                       `json:"schemaVersion"`
	Agents        []Agent                   `json:"agents"`
	Tickets       []*Ticket                 `json:"tickets"`
	Drafts        map[string]*Draft         `json:"drafts"`
	Snapshots     map[string][]*Snapshot    `json:"snapshots"`
	Mutations     map[string]MutationRecord `json:"mutations"`
}

type ModelInfo struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	LatencyMS int    `json:"latencyMs"`
	Local     bool   `json:"local"`
}

type ActiveField struct {
	Field        string          `json:"field"`
	Value        string          `json:"value"`
	VersionID    string          `json:"versionId"`
	Version      int             `json:"version"`
	Source       Source          `json:"source"`
	Author       Agent           `json:"author"`
	UpdatedAt    time.Time       `json:"updatedAt"`
	History      []*FieldVersion `json:"history"`
	OpenConflict *ConflictView   `json:"openConflict,omitempty"`
}

type ConflictView struct {
	ID                string        `json:"id"`
	Field             string        `json:"field"`
	Status            string        `json:"status"`
	Base              *FieldVersion `json:"base"`
	Current           *FieldVersion `json:"current"`
	Incoming          *FieldVersion `json:"incoming"`
	CreatedBy         Agent         `json:"createdBy"`
	CreatedAt         time.Time     `json:"createdAt"`
	ResolvedVersionID string        `json:"resolvedVersionId,omitempty"`
}

type WorkView struct {
	TicketID      string                  `json:"ticketId"`
	Revision      int64                   `json:"revision"`
	Fields        map[string]*ActiveField `json:"fields"`
	Conflicts     []*ConflictView         `json:"conflicts"`
	OpenConflicts int                     `json:"openConflicts"`
	PendingSends  int                     `json:"pendingSends"`
	UpdatedAt     time.Time               `json:"updatedAt"`
}

type StateResponse struct {
	Ticket    *Ticket     `json:"ticket"`
	Work      *WorkView   `json:"work"`
	Snapshots []*Snapshot `json:"snapshots"`
	Agents    []Agent     `json:"agents"`
	Model     ModelInfo   `json:"model"`
}

type SaveFieldsRequest struct {
	Actor      string            `json:"actor"`
	MutationID string            `json:"mutationId"`
	Base       map[string]string `json:"baseVersions"`
	Values     map[string]string `json:"values"`
}

type GenerateRequest struct {
	Actor  string   `json:"actor"`
	Fields []string `json:"fields"`
}

type ResolveConflictRequest struct {
	Actor      string `json:"actor"`
	VersionID  string `json:"versionId"`
	MutationID string `json:"mutationId"`
}

type ActivateVersionRequest struct {
	Actor      string `json:"actor"`
	MutationID string `json:"mutationId"`
}

type AcceptSnapshotRequest struct {
	Actor      string `json:"actor"`
	MutationID string `json:"mutationId"`
}

type SendSnapshotRequest struct {
	IdempotencyKey string `json:"idempotencyKey"`
}

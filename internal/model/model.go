package model

import "time"

// Issue kinds detected while classifying or archiving a document.
const (
	IssueDuplicate = "duplicate" // identical content already exists
	IssueSameName  = "same_name" // another document uses the same file name
	IssueConflict  = "conflict"  // file name and body suggest different directories
)

// Priorities supported by the classifier.
const (
	PriorityHigh   = "high"
	PriorityNormal = "normal"
	PriorityLow    = "low"
)

// ReviewDir is the directory used when a classification conflict must be
// resolved manually instead of being auto-archived.
const ReviewDir = "review"

// Document is a single inbox item.
type Document struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Body      string    `json:"body"`
	Hash      string    `json:"hash"`
	Dir       string    `json:"dir"`
	Priority  string    `json:"priority"`
	Reasons   []string  `json:"reasons"`
	Issues    []string  `json:"issues"`
	Status    string    `json:"status"` // inbox | archived
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Batch item lifecycle states.
const (
	ItemPending    = "pending"
	ItemArchived   = "archived" // moved into the archive
	ItemReview     = "review"   // archived under review due to conflict
	ItemSkipped    = "skipped"  // duplicate, never moved
	ItemFailed     = "failed"   // archiving error, still in inbox
	ItemRolledBack = "rolled_back"
)

// Batch lifecycle states.
const (
	BatchCompleted  = "completed"
	BatchPartial    = "partial"
	BatchRolledBack = "rolled_back"
)

// ItemResult records the outcome of one document inside a batch.
type ItemResult struct {
	DocumentID string    `json:"documentId"`
	Name       string    `json:"name"`
	Status     string    `json:"status"`
	TargetDir  string    `json:"targetDir"`
	StoredName string    `json:"storedName,omitempty"`
	Priority   string    `json:"priority"`
	Issue      string    `json:"issue,omitempty"`
	Reason     string    `json:"reason,omitempty"`
	Attempts   int       `json:"attempts"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

// Batch groups one archive run with a stable identifier that survives
// retries, rollbacks and process restarts.
type Batch struct {
	ID         string       `json:"id"`
	Status     string       `json:"status"`
	ItemIDs    []string     `json:"itemIds"`
	Results    []ItemResult `json:"results"`
	CreatedAt  time.Time    `json:"createdAt"`
	UpdatedAt  time.Time    `json:"updatedAt"`
	FinishedAt *time.Time   `json:"finishedAt,omitempty"`
}

// State is the full JSON document persisted atomically to disk.
type State struct {
	NextDocSeq   int                  `json:"nextDocSeq"`
	NextBatchSeq int                  `json:"nextBatchSeq"`
	Documents    map[string]*Document `json:"documents"`
	Batches      map[string]*Batch    `json:"batches"`
}

// NewState returns an initialized empty state.
func NewState() *State {
	return &State{
		NextDocSeq:   1,
		NextBatchSeq: 1,
		Documents:    map[string]*Document{},
		Batches:      map[string]*Batch{},
	}
}

// CountByStatus tallies item results by status for batch summaries.
func (b *Batch) CountByStatus() map[string]int {
	counts := map[string]int{}
	for _, result := range b.Results {
		counts[result.Status]++
	}
	return counts
}

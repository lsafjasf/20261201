package main

// SourceKind identifies which CRM collection a brief item came from.
type SourceKind string

const (
	SourceOpportunity SourceKind = "opportunity"
	SourceContact     SourceKind = "contact"
	SourceTask        SourceKind = "task"
)

type Account struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Industry string `json:"industry"`
	Tier     string `json:"tier"`
	Owner    string `json:"owner"`
}

type Opportunity struct {
	ID        string `json:"id"`
	AccountID string `json:"accountId"`
	Name      string `json:"name"`
	Stage     string `json:"stage"`
	Amount    int    `json:"amount"`
	CloseDate string `json:"closeDate"`
}

type ContactRecord struct {
	ID        string `json:"id"`
	AccountID string `json:"accountId"`
	Channel   string `json:"channel"`
	With      string `json:"with"`
	Summary   string `json:"summary"`
	At        string `json:"at"`
}

type Task struct {
	ID        string `json:"id"`
	AccountID string `json:"accountId"`
	Title     string `json:"title"`
	Due       string `json:"due"`
	Done      bool   `json:"done"`
}

// BriefItem is one line of the generated summary, linked back to its source.
type BriefItem struct {
	ID         string     `json:"id"`
	SourceKind SourceKind `json:"sourceKind"`
	SourceID   string     `json:"sourceId"`
	Text       string     `json:"text"`
	Pinned     bool       `json:"pinned"`
}

type Brief struct {
	AccountID   string      `json:"accountId"`
	GeneratedAt string      `json:"generatedAt"`
	Conclusion  string      `json:"conclusion"`
	Edited      bool        `json:"edited"`
	Items       []BriefItem `json:"items"`
}

type State struct {
	Accounts      []Account        `json:"accounts"`
	Opportunities []Opportunity    `json:"opportunities"`
	Contacts      []ContactRecord  `json:"contacts"`
	Tasks         []Task           `json:"tasks"`
	Briefs        map[string]Brief `json:"briefs"`
}

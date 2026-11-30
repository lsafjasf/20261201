package suggest

import "time"

type Recipient struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

type HistoryItem struct {
	ID           string      `json:"id"`
	Subject      string      `json:"subject"`
	To           []Recipient `json:"to"`
	BodyExcerpt  string      `json:"bodyExcerpt"`
	Source       string      `json:"source"`
	AdoptedCount int         `json:"adoptedCount"`
	CreatedAt    time.Time   `json:"createdAt"`
}

type Input struct {
	Body    string        `json:"body"`
	To      []Recipient   `json:"to"`
	Cc      []Recipient   `json:"cc"`
	History []HistoryItem `json:"-"`
}

type Candidate struct {
	ID              string   `json:"id"`
	Subject         string   `json:"subject"`
	Sources         []string `json:"sources"`
	Completeness    int      `json:"completeness"`
	LengthScore     int      `json:"lengthScore"`
	CharCount       int      `json:"charCount"`
	MergedCount     int      `json:"mergedCount"`
	Variants        []string `json:"variants,omitempty"`
	Keywords        []string `json:"keywords"`
	HasDeadline     bool     `json:"hasDeadline"`
	HasAction       bool     `json:"hasAction"`
	AddressesPeople bool     `json:"addressesPeople"`
}

type Filtered struct {
	Subject string `json:"subject"`
	Reason  string `json:"reason"`
}

type Context struct {
	RecipientCount int      `json:"recipientCount"`
	HistoryCount   int      `json:"historyCount"`
	BodyKeywords   []string `json:"bodyKeywords"`
	Deadline       string   `json:"deadline"`
	Action         string   `json:"action"`
}

type Result struct {
	Candidates  []Candidate `json:"candidates"`
	Filtered    []Filtered  `json:"filtered"`
	Context     Context     `json:"context"`
	Model       string      `json:"model"`
	GeneratedAt time.Time   `json:"generatedAt"`
}

type rawCandidate struct {
	Subject string
	Sources []string
}

type ComparisonItem struct {
	ID             string    `json:"id"`
	Subject        string    `json:"subject"`
	Length         int       `json:"length"`
	Recipients     []string  `json:"recipients"`
	CreatedAt      time.Time `json:"createdAt"`
	AdoptedCount   int       `json:"adoptedCount"`
	Keywords       []string  `json:"keywords"`
	UniqueKeywords []string  `json:"uniqueKeywords"`
}

type Comparison struct {
	Items       []ComparisonItem `json:"items"`
	Shared      []string         `json:"shared"`
	Summary     string           `json:"summary"`
	GeneratedAt time.Time        `json:"generatedAt"`
}

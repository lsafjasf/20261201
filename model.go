package main

import "time"

type Scenario struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Order       int      `json:"order"`
	Keywords    []string `json:"keywords"`
}

type KnowledgeEntry struct {
	ID            string    `json:"id"`
	QuestionID    string    `json:"question_id"`
	Question      string    `json:"question"`
	ScenarioID    string    `json:"scenario_id"`
	PolicyVersion string    `json:"policy_version"`
	Reference     string    `json:"reference"`
	Status        string    `json:"status"`
	EffectiveAt   time.Time `json:"effective_at"`
	UpdatedAt     time.Time `json:"updated_at"`
	Summary       string    `json:"summary"`
	Answer        string    `json:"answer"`
	Keywords      []string  `json:"keywords"`
	Source        string    `json:"source"`
	Owner         string    `json:"owner"`
}

type Adoption struct {
	ID                    string     `json:"id"`
	QuestionID            string     `json:"question_id"`
	KnowledgeID           string     `json:"knowledge_id"`
	Reference             string     `json:"reference"`
	PolicyVersion         string     `json:"policy_version"`
	Question              string     `json:"question"`
	AnswerSnapshot        string     `json:"answer_snapshot"`
	PolicySummarySnapshot string     `json:"policy_summary_snapshot"`
	CustomerMessage       string     `json:"customer_message"`
	AdoptedBy             string     `json:"adopted_by"`
	AdoptedAt             time.Time  `json:"adopted_at"`
	SourceUpdatedAt       time.Time  `json:"source_updated_at"`
	ReviewStatus          string     `json:"review_status"`
	ReviewReason          string     `json:"review_reason"`
	ReviewedAt            *time.Time `json:"reviewed_at"`
	ReviewNote            string     `json:"review_note"`
}

type Candidate struct {
	ID            string    `json:"id"`
	QuestionID    string    `json:"question_id"`
	KnowledgeID   string    `json:"knowledge_id"`
	Reference     string    `json:"reference"`
	PolicyVersion string    `json:"policy_version"`
	Content       string    `json:"content"`
	Note          string    `json:"note"`
	Status        string    `json:"status"`
	SubmittedBy   string    `json:"submitted_by"`
	SubmittedAt   time.Time `json:"submitted_at"`
}

type MockTrace struct {
	Provider      string   `json:"provider"`
	Model         string   `json:"model"`
	Intent        string   `json:"intent"`
	Sentiment     string   `json:"sentiment"`
	Keywords      []string `json:"keywords"`
	ScenarioOrder []string `json:"scenario_order"`
	Summary       string   `json:"summary"`
}

type MatchedResponse struct {
	KnowledgeEntry
	Score       int      `json:"score"`
	MatchReason []string `json:"match_reason"`
}

type ResultGroup struct {
	QuestionID string            `json:"question_id"`
	Question   string            `json:"question"`
	Conflict   bool              `json:"conflict"`
	Score      int               `json:"score"`
	Responses  []MatchedResponse `json:"responses"`
}

type ScenarioResults struct {
	Scenario Scenario      `json:"scenario"`
	Score    int           `json:"score"`
	Groups   []ResultGroup `json:"groups"`
}

type MatchResult struct {
	Model         MockTrace         `json:"model"`
	Scenarios     []ScenarioResults `json:"scenarios"`
	ResultCount   int               `json:"result_count"`
	ConflictCount int               `json:"conflict_count"`
	MatchedAt     time.Time         `json:"matched_at"`
}

type Stats struct {
	Questions      int `json:"questions"`
	Conflicts      int `json:"conflicts"`
	Adoptions      int `json:"adoptions"`
	NeedsReview    int `json:"needs_review"`
	Candidates     int `json:"candidates"`
	KnowledgeItems int `json:"knowledge_items"`
}

type Bootstrap struct {
	Scenarios  []Scenario       `json:"scenarios"`
	Knowledge  []KnowledgeEntry `json:"knowledge"`
	Adoptions  []Adoption       `json:"adoptions"`
	Candidates []Candidate      `json:"candidates"`
	Stats      Stats            `json:"stats"`
	Model      MockTrace        `json:"model"`
	ServerTime time.Time        `json:"server_time"`
}

type PublishResult struct {
	Knowledge       KnowledgeEntry `json:"knowledge"`
	PreviousVersion string         `json:"previous_version"`
	ReviewCount     int            `json:"review_count"`
}

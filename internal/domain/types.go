package domain

import "time"

type Workspace struct {
	Report        Report        `json:"report"`
	Sources       []Source      `json:"sources"`
	Claims        []Claim       `json:"claims"`
	ManualEntries []ManualEntry `json:"manual_entries"`
	Activity      []Activity    `json:"activity"`
}

type Report struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Subtitle    string    `json:"subtitle"`
	Author      string    `json:"author"`
	PublishedAt string    `json:"published_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	Issue       string    `json:"issue"`
}

type Source struct {
	ID              string    `json:"id"`
	GroupKey        string    `json:"group_key"`
	Title           string    `json:"title"`
	Publisher       string    `json:"publisher"`
	URL             string    `json:"url"`
	PublishedAt     string    `json:"published_at"`
	RetrievedAt     time.Time `json:"retrieved_at"`
	UpdatedAt       time.Time `json:"updated_at"`
	Version         string    `json:"version"`
	PreviousVersion string    `json:"previous_version,omitempty"`
	UpdateSummary   string    `json:"update_summary,omitempty"`
	Content         []string  `json:"content"`
}

type Claim struct {
	ID          string     `json:"id"`
	Section     string     `json:"section"`
	SectionName string     `json:"section_name"`
	Order       int        `json:"order"`
	Text        string     `json:"text"`
	Citations   []Citation `json:"citations"`
	Note        string     `json:"note,omitempty"`
}

type Citation struct {
	ID            string    `json:"id"`
	SourceID      string    `json:"source_id"`
	SourceVersion string    `json:"source_version,omitempty"`
	Original      string    `json:"original,omitempty"`
	Quote         string    `json:"quote,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

type ManualEntry struct {
	ID           string    `json:"id"`
	Section      string    `json:"section"`
	SectionName  string    `json:"section_name"`
	AnchorAfter  string    `json:"anchor_after,omitempty"`
	Raw          string    `json:"raw"`
	Reason       string    `json:"reason"`
	Note         string    `json:"note,omitempty"`
	Resolved     bool      `json:"resolved"`
	LastReviewed time.Time `json:"last_reviewed,omitempty"`
}

type Activity struct {
	ID      string    `json:"id"`
	Kind    string    `json:"kind"`
	Message string    `json:"message"`
	At      time.Time `json:"at"`
}

type ModelInfo struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Mode      string `json:"mode"`
	LatencyMS int    `json:"latency_ms"`
}

type Segment struct {
	Type       string `json:"type"`
	Text       string `json:"text,omitempty"`
	CitationID string `json:"citation_id,omitempty"`
	Marker     string `json:"marker,omitempty"`
	Number     int    `json:"number,omitempty"`
	Status     string `json:"status,omitempty"`
	Duplicate  bool   `json:"duplicate,omitempty"`
}

type CitationResult struct {
	CitationID      string   `json:"citation_id"`
	SourceID        string   `json:"source_id"`
	GroupID         string   `json:"group_id,omitempty"`
	Number          int      `json:"number,omitempty"`
	Marker          string   `json:"marker"`
	Status          string   `json:"status"`
	Relation        string   `json:"relation,omitempty"`
	Score           float64  `json:"score"`
	Evidence        string   `json:"evidence,omitempty"`
	MatchedTerms    []string `json:"matched_terms,omitempty"`
	SourceTitle     string   `json:"source_title,omitempty"`
	Publisher       string   `json:"publisher,omitempty"`
	SourceURL       string   `json:"source_url,omitempty"`
	CapturedVersion string   `json:"captured_version,omitempty"`
	CurrentVersion  string   `json:"current_version,omitempty"`
	SourceUpdated   bool     `json:"source_updated,omitempty"`
	Duplicate       bool     `json:"duplicate,omitempty"`
	Note            string   `json:"note,omitempty"`
}

type ClaimResult struct {
	ID             string           `json:"id"`
	Section        string           `json:"section"`
	SectionName    string           `json:"section_name"`
	Order          int              `json:"order"`
	Text           string           `json:"text"`
	RenderedText   string           `json:"rendered_text"`
	Segments       []Segment        `json:"segments"`
	Citations      []CitationResult `json:"citations"`
	Verdict        string           `json:"verdict"`
	VerdictLabel   string           `json:"verdict_label"`
	Explanation    string           `json:"explanation"`
	Confidence     float64          `json:"confidence"`
	SourceCount    int              `json:"source_count"`
	SupportCount   int              `json:"support_count"`
	ConflictCount  int              `json:"conflict_count"`
	ReviewReasons  []string         `json:"review_reasons"`
	DuplicateCount int              `json:"duplicate_count"`
	Note           string           `json:"note,omitempty"`
}

type SourceAlias struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Publisher   string    `json:"publisher"`
	URL         string    `json:"url"`
	Version     string    `json:"version"`
	UpdatedAt   time.Time `json:"updated_at"`
	RetrievedAt time.Time `json:"retrieved_at"`
}

type Backlink struct {
	ClaimID string `json:"claim_id"`
	Order   int    `json:"order"`
	Section string `json:"section"`
	Marker  string `json:"marker"`
}

type SourceGroup struct {
	ID             string        `json:"id"`
	Number         int           `json:"number,omitempty"`
	Primary        Source        `json:"primary"`
	Aliases        []SourceAlias `json:"aliases,omitempty"`
	DuplicateCount int           `json:"duplicate_count"`
	CitedBy        []Backlink    `json:"cited_by,omitempty"`
	Uncited        bool          `json:"uncited"`
}

type Stats struct {
	Claims             int `json:"claims"`
	Corroborated       int `json:"corroborated"`
	SingleSource       int `json:"single_source"`
	Conflicts          int `json:"conflicts"`
	NeedsReview        int `json:"needs_review"`
	InvalidCitations   int `json:"invalid_citations"`
	StaleSources       int `json:"stale_sources"`
	DuplicateCitations int `json:"duplicate_citations"`
	ManualEntries      int `json:"manual_entries"`
	UnresolvedManual   int `json:"unresolved_manual"`
}

type Computed struct {
	Report        Report        `json:"report"`
	Claims        []ClaimResult `json:"claims"`
	SourceGroups  []SourceGroup `json:"source_groups"`
	ManualEntries []ManualEntry `json:"manual_entries"`
	Activity      []Activity    `json:"activity"`
	Stats         Stats         `json:"stats"`
	Model         ModelInfo     `json:"model"`
	GeneratedAt   time.Time     `json:"generated_at"`
}

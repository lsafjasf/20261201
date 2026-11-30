package contentreview

import "time"

type Severity string

const (
	SeverityBlocking Severity = "blocking"
	SeverityAdvisory Severity = "advisory"
)

type FindingStatus string

const (
	FindingOpen     FindingStatus = "open"
	FindingResolved FindingStatus = "resolved"
	FindingIgnored  FindingStatus = "ignored"
)

type Channel string

const (
	ChannelContent     Channel = "content"
	ChannelAttachments Channel = "attachments"
)

type Attachment struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	URL       string `json:"url,omitempty"`
	SizeKB    int64  `json:"sizeKB,omitempty"`
	Extension string `json:"extension,omitempty"`
	Text      string `json:"text,omitempty"`
}

type Finding struct {
	ID             string        `json:"id"`
	RuleID         string        `json:"ruleId"`
	RuleVersionID  string        `json:"ruleVersionId"`
	RuleName       string        `json:"ruleName"`
	Severity       Severity      `json:"severity"`
	Status         FindingStatus `json:"status"`
	Channel        Channel       `json:"channel"`
	Scope          string        `json:"scope"`
	AttachmentID   string        `json:"attachmentId,omitempty"`
	Message        string        `json:"message"`
	Detail         string        `json:"detail"`
	Priority       int           `json:"priority"`
	ConflictGroup  string        `json:"conflictGroup,omitempty"`
	ConflictWinner bool          `json:"conflictWinner"`
	ConflictNote   string        `json:"conflictNote,omitempty"`
	FirstSeenAt    time.Time     `json:"firstSeenAt"`
	LastSeenAt     time.Time     `json:"lastSeenAt"`
	EvaluatedAt    time.Time     `json:"evaluatedAt"`
	ResolvedAt     *time.Time    `json:"resolvedAt,omitempty"`
	IgnoreReason   string        `json:"ignoreReason,omitempty"`
	IgnoredBy      string        `json:"ignoredBy,omitempty"`
	IgnoredAt      *time.Time    `json:"ignoredAt,omitempty"`
	ReopenCount    int           `json:"reopenCount,omitempty"`
}

type Conflict struct {
	ID              string   `json:"id"`
	Group           string   `json:"group"`
	Title           string   `json:"title"`
	RuleIDs         []string `json:"ruleIds"`
	FindingIDs      []string `json:"findingIds"`
	WinnerRuleID    string   `json:"winnerRuleId"`
	WinnerFindingID string   `json:"winnerFindingId"`
	WinnerPriority  int      `json:"winnerPriority"`
	Summary         string   `json:"summary"`
}

type Article struct {
	ID           string       `json:"id"`
	Title        string       `json:"title"`
	Type         string       `json:"type"`
	Body         string       `json:"body"`
	Attachments  []Attachment `json:"attachments"`
	Findings     []Finding    `json:"findings"`
	Conflicts    []Conflict   `json:"conflicts"`
	LatestRunID  string       `json:"latestRunId,omitempty"`
	CreatedAt    time.Time    `json:"createdAt"`
	UpdatedAt    time.Time    `json:"updatedAt"`
	LastReviewed time.Time    `json:"lastReviewed,omitempty"`
}

type RuleCheck struct {
	Kind       string   `json:"kind"`
	Min        int      `json:"min,omitempty"`
	Max        int      `json:"max,omitempty"`
	Terms      []string `json:"terms,omitempty"`
	Signal     string   `json:"signal,omitempty"`
	Threshold  float64  `json:"threshold,omitempty"`
	Direction  string   `json:"direction,omitempty"`
	Extensions []string `json:"extensions,omitempty"`
}

type Rule struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	Description   string    `json:"description"`
	Severity      Severity  `json:"severity"`
	Channel       Channel   `json:"channel"`
	Scope         string    `json:"scope"`
	Priority      int       `json:"priority"`
	ConflictGroup string    `json:"conflictGroup,omitempty"`
	ConflictNote  string    `json:"conflictNote,omitempty"`
	Check         RuleCheck `json:"check"`
}

type RuleVersion struct {
	ID            string `json:"id"`
	ArticleType   string `json:"articleType"`
	TypeLabel     string `json:"typeLabel"`
	Version       int    `json:"version"`
	EffectiveDate string `json:"effectiveDate"`
	Active        bool   `json:"active"`
	Rules         []Rule `json:"rules"`
}

type ModelInfo struct {
	Provider      string `json:"provider"`
	Name          string `json:"name"`
	Version       string `json:"version"`
	Deterministic bool   `json:"deterministic"`
	Description   string `json:"description"`
}

type Catalog struct {
	Model    ModelInfo     `json:"model"`
	Versions []RuleVersion `json:"versions"`
}

type ReviewStats struct {
	BlockingOpen  int    `json:"blockingOpen"`
	AdvisoryOpen  int    `json:"advisoryOpen"`
	Ignored       int    `json:"ignored"`
	Resolved      int    `json:"resolved"`
	Total         int    `json:"total"`
	Conflicts     int    `json:"conflicts"`
	Decision      string `json:"decision"`
	DecisionLabel string `json:"decisionLabel"`
	DecisionNote  string `json:"decisionNote"`
}

type ReviewRun struct {
	ID               string      `json:"id"`
	ArticleID        string      `json:"articleId"`
	RuleVersionID    string      `json:"ruleVersionId"`
	Trigger          string      `json:"trigger"`
	Channels         []Channel   `json:"channels"`
	EvaluatedRuleIDs []string    `json:"evaluatedRuleIds"`
	NewFindings      int         `json:"newFindings"`
	Persisting       int         `json:"persisting"`
	ResolvedNow      int         `json:"resolvedNow"`
	Reopened         int         `json:"reopened"`
	Preserved        int         `json:"preserved"`
	Stats            ReviewStats `json:"stats"`
	Conflicts        []Conflict  `json:"conflicts"`
	StartedAt        time.Time   `json:"startedAt"`
	FinishedAt       time.Time   `json:"finishedAt"`
}

type AuditEntry struct {
	ID        string    `json:"id"`
	ArticleID string    `json:"articleId"`
	FindingID string    `json:"findingId"`
	Action    string    `json:"action"`
	Reason    string    `json:"reason"`
	Actor     string    `json:"actor"`
	CreatedAt time.Time `json:"createdAt"`
}

type State struct {
	Articles []Article    `json:"articles"`
	Runs     []ReviewRun  `json:"runs"`
	Audits   []AuditEntry `json:"audits"`
}

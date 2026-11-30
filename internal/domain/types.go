package domain

import "time"

const (
	LinkAllowed   = "allowed"
	LinkRequired  = "required"
	LinkForbidden = "forbidden"
)

type Fact struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Value string `json:"value"`
}

type Angle struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Hook    string `json:"hook"`
	ClaimID string `json:"claimId"`
	Claim   string `json:"claim"`
}

type Issue struct {
	Code     string `json:"code"`
	Message  string `json:"message"`
	Severity string `json:"severity"`
}

type CheckResult struct {
	Valid     bool      `json:"valid"`
	Length    int       `json:"length"`
	Limit     int       `json:"limit"`
	LinkCount int       `json:"linkCount"`
	Issues    []Issue   `json:"issues"`
	CheckedAt time.Time `json:"checkedAt"`
}

type Variant struct {
	Channel      string      `json:"channel"`
	ChannelName  string      `json:"channelName"`
	Angle        Angle       `json:"angle"`
	Content      string      `json:"content"`
	RulesVersion string      `json:"rulesVersion"`
	Check        CheckResult `json:"check"`
	GeneratedAt  time.Time   `json:"generatedAt"`
	UpdatedAt    time.Time   `json:"updatedAt"`
}

type AngleReview struct {
	Valid     bool      `json:"valid"`
	Summary   string    `json:"summary"`
	Details   []string  `json:"details"`
	CheckedAt time.Time `json:"checkedAt"`
}

type Campaign struct {
	ID          string      `json:"id"`
	Title       string      `json:"title"`
	Brief       string      `json:"brief"`
	Facts       []Fact      `json:"facts"`
	Variants    []Variant   `json:"variants"`
	AngleReview AngleReview `json:"angleReview"`
	Revision    int64       `json:"revision"`
	CreatedAt   time.Time   `json:"createdAt"`
	UpdatedAt   time.Time   `json:"updatedAt"`
}

type CampaignSummary struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Revision  int64     `json:"revision"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type ChannelRule struct {
	Channel          string   `json:"channel"`
	Name             string   `json:"name"`
	Description      string   `json:"description"`
	MaxLength        int      `json:"maxLength"`
	LinkPolicy       string   `json:"linkPolicy"`
	MaxLinks         int      `json:"maxLinks"`
	ForbiddenPhrases []string `json:"forbiddenPhrases"`
}

type RuleVersion struct {
	Version     string                 `json:"version"`
	EffectiveAt time.Time              `json:"effectiveAt"`
	Note        string                 `json:"note"`
	Changes     []string               `json:"changes"`
	Channels    map[string]ChannelRule `json:"channels"`
}

type RuleBook struct {
	ActiveVersion string        `json:"activeVersion"`
	Versions      []RuleVersion `json:"versions"`
}

type RuleSummary struct {
	Version     string    `json:"version"`
	EffectiveAt time.Time `json:"effectiveAt"`
	Note        string    `json:"note"`
	Changes     []string  `json:"changes"`
	Active      bool      `json:"active"`
}

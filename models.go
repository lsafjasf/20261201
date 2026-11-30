package main

const (
	EvidenceValid       = "valid"
	EvidenceConflicting = "conflicting"

	ReviewPending    = "pending"
	ReviewApproved   = "approved"
	ReviewRejected   = "rejected"
	ReviewSuperseded = "superseded"

	OutcomeApprove = "approve"
	OutcomeReject  = "reject"
)

type Customer struct {
	Name        string `json:"name"`
	PhoneMasked string `json:"phoneMasked"`
}

type Order struct {
	ID               string     `json:"id"`
	Number           string     `json:"number"`
	Customer         Customer   `json:"customer"`
	AmountCents      int64      `json:"amountCents"`
	Currency         string     `json:"currency"`
	Status           string     `json:"status"`
	Category         string     `json:"category"`
	CategoryName     string     `json:"categoryName"`
	PurchasedAt      string     `json:"purchasedAt"`
	DeliveredAt      string     `json:"deliveredAt,omitempty"`
	PolicyVersion    string     `json:"policyVersion"`
	EvidenceRevision int        `json:"evidenceRevision"`
	Evidence         []Evidence `json:"evidence"`
	UpdatedAt        string     `json:"updatedAt"`
}

type Evidence struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Label    string `json:"label"`
	State    string `json:"state"`
	FileName string `json:"fileName,omitempty"`
	Note     string `json:"note,omitempty"`
	AddedBy  string `json:"addedBy"`
	AddedAt  string `json:"addedAt"`
}

type EvidenceRequirement struct {
	Kind  string `json:"kind"`
	Label string `json:"label"`
}

type PolicyException struct {
	Category string `json:"category"`
	Title    string `json:"title"`
	Detail   string `json:"detail"`
}

type Policy struct {
	Version          string                `json:"version"`
	Name             string                `json:"name"`
	EffectiveFrom    string                `json:"effectiveFrom"`
	RefundWindowDays int                   `json:"refundWindowDays"`
	AllowedStatuses  []string              `json:"allowedStatuses"`
	RequiredEvidence []EvidenceRequirement `json:"requiredEvidence"`
	Exceptions       []PolicyException     `json:"exceptions"`
}

type EvidenceCompleteness struct {
	RequiredCount    int      `json:"requiredCount"`
	ValidCount       int      `json:"validCount"`
	ConflictingCount int      `json:"conflictingCount"`
	Missing          []string `json:"missing"`
	Percent          int      `json:"percent"`
	Complete         bool     `json:"complete"`
}

type RuleHit struct {
	Code     string `json:"code"`
	Title    string `json:"title"`
	Severity string `json:"severity"`
	Detail   string `json:"detail"`
}

type RuleCheck struct {
	Code   string `json:"code"`
	Title  string `json:"title"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail"`
}

type RuleEvaluation struct {
	Passed      bool        `json:"passed"`
	Hits        []RuleHit   `json:"hits"`
	Checks      []RuleCheck `json:"checks"`
	EvaluatedAt string      `json:"evaluatedAt"`
}

type ModelSuggestion struct {
	Provider    string   `json:"provider"`
	Model       string   `json:"model"`
	Suggestion  string   `json:"suggestion"`
	Confidence  float64  `json:"confidence"`
	Rationale   []string `json:"rationale"`
	GeneratedAt string   `json:"generatedAt"`
}

type Decision struct {
	Outcome   string `json:"outcome"`
	Operator  string `json:"operator"`
	Opinion   string `json:"opinion"`
	DecidedAt string `json:"decidedAt"`
}

type Review struct {
	ID                   string               `json:"id"`
	OrderID              string               `json:"orderId"`
	Version              int                  `json:"version"`
	PolicyVersion        string               `json:"policyVersion"`
	OrderStatus          string               `json:"orderStatus"`
	EvidenceRevision     int                  `json:"evidenceRevision"`
	CreatedAt            string               `json:"createdAt"`
	CreatedBy            string               `json:"createdBy"`
	PreviousReviewID     string               `json:"previousReviewId,omitempty"`
	SupersededBy         string               `json:"supersededBy,omitempty"`
	Evidence             []Evidence           `json:"evidence"`
	EvidenceCompleteness EvidenceCompleteness `json:"evidenceCompleteness"`
	Rules                RuleEvaluation       `json:"rules"`
	Model                ModelSuggestion      `json:"model"`
	ManualRequired       bool                 `json:"manualRequired"`
	ManualReasons        []string             `json:"manualReasons"`
	Status               string               `json:"status"`
	Decision             *Decision            `json:"decision,omitempty"`
}

type OrderSummary struct {
	ID                     string `json:"id"`
	Number                 string `json:"number"`
	CustomerName           string `json:"customerName"`
	AmountCents            int64  `json:"amountCents"`
	Currency               string `json:"currency"`
	Status                 string `json:"status"`
	CategoryName           string `json:"categoryName"`
	PolicyVersion          string `json:"policyVersion"`
	EvidencePercent        int    `json:"evidencePercent"`
	ConflictingCount       int    `json:"conflictingCount"`
	ReviewID               string `json:"reviewId"`
	ReviewVersion          int    `json:"reviewVersion"`
	ReviewStatus           string `json:"reviewStatus"`
	ModelSuggestion        string `json:"modelSuggestion"`
	ManualRequired         bool   `json:"manualRequired"`
	HitsCount              int    `json:"hitsCount"`
	ReviewCount            int    `json:"reviewCount"`
	EvidenceRevision       int    `json:"evidenceRevision"`
	ReviewEvidenceRevision int    `json:"reviewEvidenceRevision"`
	ReviewStale            bool   `json:"reviewStale"`
	UpdatedAt              string `json:"updatedAt"`
}

type OrderDetail struct {
	Order         Order    `json:"order"`
	Policy        Policy   `json:"policy"`
	Reviews       []Review `json:"reviews"`
	CurrentReview *Review  `json:"currentReview"`
	ReviewStale   bool     `json:"reviewStale"`
}

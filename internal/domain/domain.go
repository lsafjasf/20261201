package domain

import "strings"

type User struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Company     string  `json:"company"`
	Plan        string  `json:"plan"`
	MRR         int     `json:"mrr"`
	ChurnDate   string  `json:"churnDate"`
	TenureMonth int     `json:"tenureMonths"`
	Owner       string  `json:"owner"`
	Signals     Signals `json:"signals"`
}

type Signals struct {
	BillingIncreasePct int      `json:"billingIncreasePct"`
	UsageDropPct       int      `json:"usageDropPct"`
	SupportTickets     int      `json:"supportTickets"`
	UnresolvedTickets  int      `json:"unresolvedTickets"`
	FeatureRequests    []string `json:"featureRequests"`
	CompetitorMentions int      `json:"competitorMentions"`
	NPS                int      `json:"nps"`
	LastActiveDays     int      `json:"lastActiveDays"`
	Feedback           string   `json:"feedback"`
}

type Evidence struct {
	Source     string `json:"source"`
	Kind       string `json:"kind"`
	Title      string `json:"title"`
	Detail     string `json:"detail"`
	Weight     int    `json:"weight,omitempty"`
	ObservedAt string `json:"observedAt,omitempty"`
}

type Reason struct {
	Code     string     `json:"code"`
	Label    string     `json:"label"`
	Score    int        `json:"score"`
	Rank     int        `json:"rank"`
	Summary  string     `json:"summary"`
	Evidence []Evidence `json:"evidence"`
}

type Classification struct {
	ID               string   `json:"id"`
	UserID           string   `json:"userId"`
	Version          int      `json:"version"`
	CreatedAt        string   `json:"createdAt"`
	Strategy         string   `json:"strategy"`
	RuleVersion      string   `json:"ruleVersion"`
	ModelVersion     string   `json:"modelVersion"`
	PrimaryReason    string   `json:"primaryReason"`
	Reasons          []Reason `json:"reasons"`
	Note             string   `json:"note,omitempty"`
	Actor            string   `json:"actor,omitempty"`
	BasedOnVersionID string   `json:"basedOnVersionId,omitempty"`
	ChangeSummary    string   `json:"changeSummary,omitempty"`
}

func (c Classification) SecondaryCodes() []string {
	result := make([]string, 0, len(c.Reasons))
	for _, reason := range c.Reasons {
		if reason.Rank > 1 {
			result = append(result, reason.Code)
		}
	}
	return result
}

func (c Classification) ReasonCodes() []string {
	result := make([]string, 0, len(c.Reasons))
	for _, reason := range c.Reasons {
		result = append(result, reason.Code)
	}
	return result
}

func (c Classification) Fingerprint() string {
	parts := make([]string, 0, len(c.Reasons)+1)
	parts = append(parts, c.PrimaryReason)
	for _, reason := range c.Reasons {
		if reason.Rank > 1 {
			parts = append(parts, reason.Code)
		}
	}
	return strings.Join(parts, ">")
}

type EngineConfig struct {
	Strategy     string `json:"strategy"`
	RuleVersion  string `json:"ruleVersion"`
	ModelVersion string `json:"modelVersion"`
}

type ReasonMeta struct {
	Code        string `json:"code"`
	Label       string `json:"label"`
	Color       string `json:"color"`
	Description string `json:"description"`
}

var ReasonCatalog = []ReasonMeta{
	{Code: "price", Label: "价格", Color: "#e88952", Description: "价格、预算或续费成本不匹配"},
	{Code: "feature", Label: "功能与产品能力", Color: "#4e8ee8", Description: "能力缺口或关键需求未满足"},
	{Code: "service", Label: "服务体验", Color: "#a875d5", Description: "响应、交付或支持体验不佳"},
	{Code: "competitor", Label: "竞品替代", Color: "#d45b76", Description: "被竞品替换或主动迁移"},
	{Code: "engagement", Label: "使用与价值感", Color: "#4faaa0", Description: "使用下降、价值感不足或低活跃"},
}

func ReasonLabel(code string) string {
	for _, reason := range ReasonCatalog {
		if reason.Code == code {
			return reason.Label
		}
	}
	return code
}

func ValidReason(code string) bool {
	for _, reason := range ReasonCatalog {
		if reason.Code == code {
			return true
		}
	}
	return false
}

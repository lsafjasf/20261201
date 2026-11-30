package main

import "time"

const (
	statusOpen    = "open"
	statusIgnored = "ignored"
)

type RoleDef struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Description string   `json:"description"`
	Departments []string `json:"departments"`
}

type PeriodDef struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Days  int    `json:"days"`
}

var roleDefs = []RoleDef{
	{Key: "all", Label: "知识运营", Description: "全部部门", Departments: nil},
	{Key: "service", Label: "客服主管", Description: "客服中心 · 售后支持", Departments: []string{"客服中心", "售后支持"}},
	{Key: "product", Label: "产品负责人", Description: "产品团队 · 技术团队", Departments: []string{"产品团队", "技术团队"}},
}

var periodDefs = []PeriodDef{
	{Key: "week", Label: "近 7 天", Days: 7},
	{Key: "month", Label: "近 30 天", Days: 30},
	{Key: "quarter", Label: "近 90 天", Days: 90},
}

var tenantDefs = []string{"星河科技", "云帆零售", "北辰制造", "远山教育"}
var departmentDefs = []string{"客服中心", "售后支持", "产品团队", "技术团队", "运营团队", "销售团队"}
var channelDefs = []string{"客服工单", "帮助中心", "客户群", "电话记录", "售前咨询"}

type Evidence struct {
	ID         string    `json:"id"`
	TopicID    string    `json:"topic_id"`
	Tenant     string    `json:"tenant"`
	Department string    `json:"department"`
	Channel    string    `json:"channel"`
	Session    string    `json:"session"`
	Question   string    `json:"question"`
	AskedAt    time.Time `json:"asked_at"`
	IngestedAt time.Time `json:"ingested_at"`
}

type Topic struct {
	ID                     string     `json:"id"`
	Signature              string     `json:"signature"`
	CanonicalIntent        string     `json:"canonical_intent"`
	RepresentativeQuestion string     `json:"representative_question"`
	Status                 string     `json:"status"`
	CreatedAt              time.Time  `json:"created_at"`
	UpdatedAt              time.Time  `json:"updated_at"`
	IgnoredAt              *time.Time `json:"ignored_at,omitempty"`
	IgnoredBy              string     `json:"ignored_by,omitempty"`
	IgnoreReason           string     `json:"ignore_reason,omitempty"`
	ReopenedAt             *time.Time `json:"reopened_at,omitempty"`
	ReopenCount            int        `json:"reopen_count"`
}

type TopicEvent struct {
	ID         string    `json:"id"`
	TopicID    string    `json:"topic_id"`
	Type       string    `json:"type"`
	Actor      string    `json:"actor"`
	Detail     string    `json:"detail"`
	EvidenceID string    `json:"evidence_id,omitempty"`
	At         time.Time `json:"at"`
}

type SnapshotItem struct {
	TopicID                string    `json:"topic_id"`
	RepresentativeQuestion string    `json:"representative_question"`
	Status                 string    `json:"status"`
	EvidenceCount          int       `json:"evidence_count"`
	TenantCount            int       `json:"tenant_count"`
	DepartmentCount        int       `json:"department_count"`
	FirstSeen              time.Time `json:"first_seen"`
	LastSeen               time.Time `json:"last_seen"`
}

type Snapshot struct {
	ID              string         `json:"id"`
	Period          string         `json:"period"`
	PeriodLabel     string         `json:"period_label"`
	Role            string         `json:"role"`
	RoleLabel       string         `json:"role_label"`
	Start           time.Time      `json:"start"`
	End             time.Time      `json:"end"`
	CapturedAt      time.Time      `json:"captured_at"`
	Auto            bool           `json:"auto"`
	UniqueCount     int            `json:"unique_count"`
	ActiveCount     int            `json:"active_count"`
	IgnoredCount    int            `json:"ignored_count"`
	EvidenceCount   int            `json:"evidence_count"`
	TenantCount     int            `json:"tenant_count"`
	DepartmentCount int            `json:"department_count"`
	ReopenedCount   int            `json:"reopened_count"`
	Items           []SnapshotItem `json:"items"`
}

type StoreData struct {
	Version   int          `json:"version"`
	Topics    []Topic      `json:"topics"`
	Evidence  []Evidence   `json:"evidence"`
	Events    []TopicEvent `json:"events"`
	Snapshots []Snapshot   `json:"snapshots"`
}

type SourceSummary struct {
	Tenant       string `json:"tenant"`
	Department   string `json:"department"`
	Channel      string `json:"channel"`
	SessionCount int    `json:"session_count"`
	Count        int    `json:"count"`
	LastSeen     string `json:"last_seen"`
}

type TopicView struct {
	ID                     string          `json:"id"`
	RepresentativeQuestion string          `json:"representative_question"`
	CanonicalIntent        string          `json:"canonical_intent"`
	Signature              string          `json:"signature"`
	Status                 string          `json:"status"`
	EvidenceCount          int             `json:"evidence_count"`
	TotalEvidenceCount     int             `json:"total_evidence_count"`
	SessionCount           int             `json:"session_count"`
	VariantCount           int             `json:"variant_count"`
	TenantCount            int             `json:"tenant_count"`
	DepartmentCount        int             `json:"department_count"`
	FirstSeen              time.Time       `json:"first_seen"`
	LastSeen               time.Time       `json:"last_seen"`
	DailyCounts            []int           `json:"daily_counts"`
	Sources                []SourceSummary `json:"sources"`
	Variants               []string        `json:"variants"`
	ReopenCount            int             `json:"reopen_count"`
	ReopenedAt             *time.Time      `json:"reopened_at,omitempty"`
	Events                 []TopicEvent    `json:"events"`
	IsNew                  bool            `json:"is_new"`
}

type Totals struct {
	UniqueCount     int `json:"unique_count"`
	ActiveCount     int `json:"active_count"`
	IgnoredCount    int `json:"ignored_count"`
	EvidenceCount   int `json:"evidence_count"`
	SessionCount    int `json:"session_count"`
	VariantCount    int `json:"variant_count"`
	TenantCount     int `json:"tenant_count"`
	DepartmentCount int `json:"department_count"`
	ReopenedCount   int `json:"reopened_count"`
	NewCount        int `json:"new_count"`
}

type Report struct {
	Period        PeriodDef   `json:"period"`
	Role          RoleDef     `json:"role"`
	Start         time.Time   `json:"start"`
	End           time.Time   `json:"end"`
	GeneratedAt   time.Time   `json:"generated_at"`
	Totals        Totals      `json:"totals"`
	Previous      Totals      `json:"previous"`
	Topics        []TopicView `json:"topics"`
	History       []Snapshot  `json:"history"`
	Model         *ModelInfo  `json:"model"`
	AllTimeUnique int         `json:"all_time_unique"`
	DedupNote     string      `json:"dedup_note"`
}

type ModelInfo struct {
	Name        string  `json:"name"`
	Version     string  `json:"version"`
	Mode        string  `json:"mode"`
	Threshold   float64 `json:"threshold"`
	Description string  `json:"description"`
}

type Classification struct {
	Signature  string   `json:"signature"`
	Intent     string   `json:"intent"`
	Canonical  string   `json:"canonical"`
	Confidence float64  `json:"confidence"`
	Terms      []string `json:"terms"`
	Method     string   `json:"method"`
}

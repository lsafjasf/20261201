package domain

import "time"

// Source 记录线索的一个来源。合并重复线索时来源做并集保留。
type Source struct {
	Name      string    `json:"name"`
	Reference string    `json:"reference"`
	FirstSeen time.Time `json:"firstSeen"`
}

// Attributes 是 mock 评分模型使用的线索属性。
type Attributes struct {
	Industry           string `json:"industry"`
	CompanySize        int    `json:"companySize"`
	WebsiteVisits      int    `json:"websiteVisits"`
	EmailOpens         int    `json:"emailOpens"`
	DemoRequested      bool   `json:"demoRequested"`
	WhitepaperDownload bool   `json:"whitepaperDownload"`
	LastActivityDays   int    `json:"lastActivityDays"`
	ContactTitle       string `json:"contactTitle"`
}

// FactorPoint 是单个评分因子的得分明细。
type FactorPoint struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Points int    `json:"points"`
	Detail string `json:"detail"`
}

const (
	TriggerInit   = "init"
	TriggerAuto   = "auto"
	TriggerManual = "manual"
	TriggerMerge  = "merge"
	TriggerUndo   = "undo"
)

// ScoreEvent 是一次评分变化的历史记录。
type ScoreEvent struct {
	ID       string        `json:"id"`
	Time     time.Time     `json:"time"`
	Score    int           `json:"score"`
	Delta    int           `json:"delta"`
	Trigger  string        `json:"trigger"`
	Drift    bool          `json:"drift"`
	Reasons  []FactorPoint `json:"reasons,omitempty"`
	Note     string        `json:"note,omitempty"`
	Operator string        `json:"operator,omitempty"`
}

const (
	StatusActive = "active"
	StatusMerged = "merged"
)

// Lead 是销售线索聚合根。
type Lead struct {
	ID          string        `json:"id"`
	Company     string        `json:"company"`
	ContactName string        `json:"contactName"`
	Email       string        `json:"email"`
	Phone       string        `json:"phone"`
	Attributes  Attributes    `json:"attributes"`
	Sources     []Source      `json:"sources"`
	Score       int           `json:"score"`
	Frozen      bool          `json:"frozen"`
	Status      string        `json:"status"`
	MergedInto  string        `json:"mergedInto,omitempty"`
	MergedFrom  []string      `json:"mergedFrom,omitempty"`
	History     []ScoreEvent  `json:"history"`
	LastFactors []FactorPoint `json:"lastFactors,omitempty"`
	CreatedAt   time.Time     `json:"createdAt"`
	UpdatedAt   time.Time     `json:"updatedAt"`
}

// MergeRecord 保存一次合并的完整快照，用于撤销。
type MergeRecord struct {
	ID               string     `json:"id"`
	SurvivorID       string     `json:"survivorId"`
	MergedIDs        []string   `json:"mergedIds"`
	Operator         string     `json:"operator"`
	Reason           string     `json:"reason,omitempty"`
	CreatedAt        time.Time  `json:"createdAt"`
	Undone           bool       `json:"undone"`
	UndoneAt         *time.Time `json:"undoneAt,omitempty"`
	UndoneBy         string     `json:"undoneBy,omitempty"`
	SurvivorSnapshot *Lead      `json:"survivorSnapshot"`
	MergedSnapshots  []*Lead    `json:"mergedSnapshots"`
}

// Config 是可调参数。
type Config struct {
	DriftThreshold int `json:"driftThreshold"`
}

// DB 是 JSON 文件的根结构。
type DB struct {
	Leads    []*Lead        `json:"leads"`
	Merges   []*MergeRecord `json:"merges"`
	Config   Config         `json:"config"`
	SeqLead  int            `json:"seqLead"`
	SeqEvent int            `json:"seqEvent"`
	SeqMerge int            `json:"seqMerge"`
}

package domain

import "time"

// 状态枚举：系统综合判定的三种新鲜度状态。
const (
	StatusFresh  = "fresh"  // 最新
	StatusReview = "review" // 待复核
	StatusStale  = "stale"  // 可能过期
)

// 状态变化的触发来源。
const (
	TriggerAuto        = "auto"         // 自动规则
	TriggerManual      = "manual"       // 人工确认
	TriggerSourceDrift = "source_drift" // 来源文件更新
)

// 人工确认的判定方式。
const (
	ManualConfirm = "confirm" // 人工确认仍然有效
	ManualExpire  = "expire"  // 人工标记为过期
)

// SourceRef 记录条目引用的来源及引用时刻的版本快照。
type SourceRef struct {
	SourceID         string `json:"sourceId"`
	Title            string `json:"title"`
	CitedVersion     string `json:"citedVersion"`
	CitedVersionTime string `json:"citedVersionTime"` // RFC3339，引用时来源版本时间
}

// ManualOverride 人工确认的有效期；优先级高于自动判断。
type ManualOverride struct {
	Active        bool   `json:"active"`
	Decision      string `json:"decision"`   // confirm | expire
	ValidUntil    string `json:"validUntil"` // RFC3339，人工确认的有效期截止
	Note          string `json:"note"`
	By            string `json:"by"`
	At            string `json:"at"`            // RFC3339
	Superseded    bool   `json:"superseded"`    // 被来源更新作废
	ResolvedDrift bool   `json:"resolvedDrift"` // 漂移后人工复核已覆盖本次来源更新
}

// Entry 知识条目。
type Entry struct {
	ID            string          `json:"id"`
	Title         string          `json:"title"`
	Content       string          `json:"content"`
	CreatedAt     string          `json:"createdAt"`     // RFC3339，仅作弱信号
	NextReviewAt  string          `json:"nextReviewAt"`  // RFC3339，下次复核日
	CitationCount int             `json:"citationCount"` // 引用次数
	Sources       []SourceRef     `json:"sources"`
	Manual        *ManualOverride `json:"manual,omitempty"`
	Reopened      bool            `json:"reopened"` // 来源更新后结论被重开

	// 由规则引擎计算并持久化的派生状态。
	Status       string `json:"status"`
	StatusReason string `json:"statusReason"`
	Score        int    `json:"score"`
	EvaluatedAt  string `json:"evaluatedAt"`
}

// Source 来源文件；版本更新会重开引用它的条目结论。
type Source struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	URL         string `json:"url"`
	Version     string `json:"version"`
	VersionTime string `json:"versionTime"` // RFC3339
}

// AuditEvent 状态变化日志，只追加、不修改。
type AuditEvent struct {
	ID         int       `json:"id"`
	At         time.Time `json:"at"`
	EntryID    string    `json:"entryId"`
	Action     string    `json:"action"`
	FromStatus string    `json:"fromStatus"`
	ToStatus   string    `json:"toStatus"`
	Trigger    string    `json:"trigger"`
	Detail     string    `json:"detail"`
	By         string    `json:"by"`
}

// Factor 单个评分因子的解释。
type Factor struct {
	Name   string `json:"name"`
	Score  int    `json:"score"`
	Detail string `json:"detail"`
}

// Evaluation 规则引擎的完整判定结果，便于前端解释。
type Evaluation struct {
	EntryID   string   `json:"entryId"`
	Status    string   `json:"status"`
	Score     int      `json:"score"`
	Reason    string   `json:"reason"`
	Trigger   string   `json:"trigger"`
	Factors   []Factor `json:"factors"`
	Reopened  bool     `json:"reopened"`
	DriftNote []string `json:"driftNote,omitempty"`
}

// Rules 本地 mock 的可配置规则。
type Rules struct {
	ReviewWarnDays       int `json:"reviewWarnDays"`       // 距下次复核日多少天内进入待复核
	ScoreBase            int `json:"scoreBase"`            // 基础分
	ScoreReviewDue       int `json:"scoreReviewDue"`       // 已到/过复核日扣分
	ScoreReviewSoon      int `json:"scoreReviewSoon"`      // 临近复核日扣分
	ScoreCitationStrong  int `json:"scoreCitationStrong"`  // 高引用加分阈值（次数）
	ScoreCitationBonus   int `json:"scoreCitationBonus"`   // 高引用加分
	ScoreCitationWeak    int `json:"scoreCitationWeak"`    // 低引用阈值（次数）
	ScoreCitationPenalty int `json:"scoreCitationPenalty"` // 低引用扣分
	AgeOldDays           int `json:"ageOldDays"`           // 创建超过多少天算旧
	ScoreAgePenalty      int `json:"scoreAgePenalty"`      // 旧条目扣分
	FreshAtLeast         int `json:"freshAtLeast"`         // >= 该分为最新
	ReviewAtLeast        int `json:"reviewAtLeast"`        // >= 该分为待复核，否则可能过期
}

// DefaultRules 返回内置的 mock 规则。
func DefaultRules() Rules {
	return Rules{
		ReviewWarnDays:       14,
		ScoreBase:            70,
		ScoreReviewDue:       35,
		ScoreReviewSoon:      15,
		ScoreCitationStrong:  20,
		ScoreCitationBonus:   15,
		ScoreCitationWeak:    3,
		ScoreCitationPenalty: 10,
		AgeOldDays:           365,
		ScoreAgePenalty:      10,
		FreshAtLeast:         75,
		ReviewAtLeast:        50,
	}
}

// StoreFile 持久化文件的顶层结构。
type StoreFile struct {
	Rules       Rules        `json:"rules"`
	Entries     []Entry      `json:"entries"`
	Sources     []Source     `json:"sources"`
	Audit       []AuditEvent `json:"audit"`
	NextAuditID int          `json:"nextAuditId"`
}

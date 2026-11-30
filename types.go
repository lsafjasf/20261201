package main

import "time"

// Rule 是单条品牌风格规范，Pattern 为正则表达式。
type Rule struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Pattern    string `json:"pattern"`
	Message    string `json:"message"`
	Suggestion string `json:"suggestion"`
	Severity   string `json:"severity"` // info | warn | error
	Enabled    bool   `json:"enabled"`
}

// RuleSet 是一套可切换的规范，按渠道/受众/文章类型匹配，Version 随更新递增。
type RuleSet struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Version      int       `json:"version"`
	Channels     []string  `json:"channels"`
	Audiences    []string  `json:"audiences"`
	ArticleTypes []string  `json:"articleTypes"`
	Rules        []Rule    `json:"rules"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

// Adoption 记录编辑采纳某条提示时使用的规范版本。
type Adoption struct {
	RuleSetID      string    `json:"ruleSetId"`
	RuleSetVersion int       `json:"ruleSetVersion"`
	RuleID         string    `json:"ruleId"`
	Source         string    `json:"source"` // rule | mock-model
	Sentence       string    `json:"sentence"`
	Note           string    `json:"note"`
	At             time.Time `json:"at"`
}

// Article 是一篇内容，发布后状态为 published。
type Article struct {
	ID          string     `json:"id"`
	Title       string     `json:"title"`
	Body        string     `json:"body"`
	Channel     string     `json:"channel"`
	Audience    string     `json:"audience"`
	ArticleType string     `json:"articleType"`
	Status      string     `json:"status"` // draft | published
	Adoptions   []Adoption `json:"adoptions"`
	CreatedAt   time.Time  `json:"createdAt"`
	PublishedAt time.Time  `json:"publishedAt,omitempty"`
}

// Exception 是例外申请，需负责人确认后才生效。
type Exception struct {
	ID          string    `json:"id"`
	RuleSetID   string    `json:"ruleSetId"`
	RuleID      string    `json:"ruleId"`
	Scope       string    `json:"scope"` // 命中的句子或片段
	Reason      string    `json:"reason"`
	Status      string    `json:"status"` // pending | approved | rejected
	RequestedBy string    `json:"requestedBy"`
	ReviewedBy  string    `json:"reviewedBy,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
	ReviewedAt  time.Time `json:"reviewedAt,omitempty"`
}

// Finding 是一次检查中单个句子命中的一条提示。
type Finding struct {
	RuleSetID      string `json:"ruleSetId"`
	RuleSetVersion int    `json:"ruleSetVersion"`
	RuleID         string `json:"ruleId"`
	RuleName       string `json:"ruleName"`
	Source         string `json:"source"` // rule | mock-model
	Severity       string `json:"severity"`
	Message        string `json:"message"`
	Suggestion     string `json:"suggestion"`
	Excepted       bool   `json:"excepted"` // 已被批准的例外覆盖
}

// SentenceFindings 把同一句子上的多条命中并列返回（冲突规则并列提示）。
type SentenceFindings struct {
	Sentence string    `json:"sentence"`
	Index    int       `json:"index"`
	Findings []Finding `json:"findings"`
	Conflict bool      `json:"conflict"` // 同一句命中多条规则
}

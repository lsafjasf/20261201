package model

// SummaryLen 摘要长度类型：短摘要 / 标准摘要 / 要点列表。
type SummaryLen string

const (
	LenShort    SummaryLen = "short"
	LenStandard SummaryLen = "standard"
	LenBullets  SummaryLen = "bullets"
)

// AllLens 返回 UI 中可选的全部长度，顺序即展示顺序。
func AllLens() []SummaryLen {
	return []SummaryLen{LenShort, LenStandard, LenBullets}
}

func (l SummaryLen) Label() string {
	switch l {
	case LenShort:
		return "短摘要"
	case LenStandard:
		return "标准摘要"
	case LenBullets:
		return "要点列表"
	}
	return string(l)
}

// FactStatus 事实核查结论。
type FactStatus string

const (
	FactOK       FactStatus = "supported"
	FactPartial  FactStatus = "partial"
	FactConflict FactStatus = "conflict"
)

// FactIssue 描述一条与正文不一致的事实声明。
type FactIssue struct {
	Text   string `json:"text"`
	Reason string `json:"reason"`
}

// FactCheck 事实核查结果。
type FactCheck struct {
	Status     FactStatus  `json:"status"`
	Score      float64     `json:"score"`
	CheckedAt  string      `json:"checkedAt"`
	Issues     []FactIssue `json:"issues"`
	ClaimCount int         `json:"claimCount"`
}

// CitationCoverage 引用覆盖结果。
type CitationCoverage struct {
	CitationsUsed int     `json:"citationsUsed"`
	CitationsAll  int     `json:"citationsAll"`
	Covered       int     `json:"covered"`
	Missing       int     `json:"missing"`
	Ratio         float64 `json:"ratio"`
	MissingIDs    []int   `json:"missingIds"`
	CheckedAt     string  `json:"checkedAt"`
}

// Summary 某个长度版本的摘要及其校验状态。
type Summary struct {
	Length    SummaryLen       `json:"length"`
	Content   string           `json:"content"`
	Locked    bool             `json:"locked"`
	Stale     bool             `json:"stale"`
	UpdatedAt string           `json:"updatedAt"`
	Fact      FactCheck        `json:"fact"`
	Coverage  CitationCoverage `json:"coverage"`
	LastDiff  *DiffResult      `json:"lastDiff,omitempty"`
}

// Article 一篇文章及其全部摘要版本。
type Article struct {
	ID        string                  `json:"id"`
	Title     string                  `json:"title"`
	Body      string                  `json:"body"`
	UpdatedAt string                  `json:"updatedAt"`
	Summaries map[SummaryLen]*Summary `json:"summaries"`
}

// OpKind 变更日志操作类型。
type OpKind string

const (
	OpBodyUpdate OpKind = "body_update"
	OpGenerate   OpKind = "generate"
	OpLock       OpKind = "lock"
	OpUnlock     OpKind = "unlock"
	OpEdit       OpKind = "edit"
)

// Operation 审计日志条目。
type Operation struct {
	ID      int        `json:"id"`
	Kind    OpKind     `json:"kind"`
	Length  SummaryLen `json:"length,omitempty"`
	Message string     `json:"message"`
	At      string     `json:"at"`
}

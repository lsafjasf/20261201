package model

// FieldKeys 是系统对齐简历时使用的标准字段顺序。
var FieldKeys = []string{
	"name", "email", "phone", "headline",
	"location", "skills", "summary", "experience",
}

// FieldLabels 字段键到中文标签的映射。
var FieldLabels = map[string]string{
	"name":       "姓名",
	"email":      "邮箱",
	"phone":      "电话",
	"headline":   "求职意向",
	"location":   "所在地",
	"skills":     "技能",
	"summary":    "个人简介",
	"experience": "工作经历",
}

const (
	StatusPending  = "pending"
	StatusAccepted = "accepted"
	StatusRejected = "rejected"
	StatusConflict = "conflict"
)

const (
	ActionInit     = "init"
	ActionUpload   = "upload"
	ActionAccept   = "accept"
	ActionReject   = "reject"
	ActionRollback = "rollback"
	ActionConflict = "conflict"
)

// ResumeVersion 是一次简历上传解析后的版本快照，值与来源都在此保留。
type ResumeVersion struct {
	ID         string            `json:"id"`
	Source     string            `json:"source"`
	Parser     string            `json:"parser"`
	UploadedAt string            `json:"uploaded_at"`
	RawContent string            `json:"raw_content"`
	Values     map[string]string `json:"values"`
}

// FieldState 是单个字段当前的审核确认状态，Rev 用于乐观并发控制。
type FieldState struct {
	Key           string `json:"key"`
	Current       string `json:"current"`
	SourceVersion string `json:"source_version"`
	Rev           int    `json:"rev"`
	Status        string `json:"status"`
	UpdatedBy     string `json:"updated_by"`
	UpdatedAt     string `json:"updated_at"`
}

// ConflictRecord 记录两名审核人并发修改同一字段时产生的冲突。
type ConflictRecord struct {
	ID              string `json:"id"`
	At              string `json:"at"`
	Field           string `json:"field"`
	AttemptedBy     string `json:"attempted_by"`
	AttemptedAction string `json:"attempted_action"`
	AttemptedValue  string `json:"attempted_value"`
	ExpectedRev     int    `json:"expected_rev"`
	CurrentRev      int    `json:"current_rev"`
	CurrentValue    string `json:"current_value"`
	CurrentBy       string `json:"current_by"`
	Resolved        bool   `json:"resolved"`
	ResolvedAt      string `json:"resolved_at,omitempty"`
}

// AuditEvent 是所有可追溯操作的统一记录。
type AuditEvent struct {
	ID          string `json:"id"`
	At          string `json:"at"`
	Action      string `json:"action"`
	CandidateID string `json:"candidate_id"`
	Field       string `json:"field,omitempty"`
	Reviewer    string `json:"reviewer,omitempty"`
	Version     string `json:"version,omitempty"`
	FromValue   string `json:"from_value,omitempty"`
	ToValue     string `json:"to_value,omitempty"`
	FromSource  string `json:"from_source,omitempty"`
	ToSource    string `json:"to_source,omitempty"`
	RevBefore   int    `json:"rev_before"`
	RevAfter    int    `json:"rev_after"`
	Note        string `json:"note,omitempty"`
}

// Candidate 是聚合根，整体序列化为一个 JSON 文件。
type Candidate struct {
	ID        string                 `json:"id"`
	Name      string                 `json:"name"`
	CreatedAt string                 `json:"created_at"`
	Seq       int                    `json:"seq"`
	Versions  []ResumeVersion        `json:"versions"`
	Fields    map[string]*FieldState `json:"fields"`
	Conflicts []ConflictRecord       `json:"conflicts"`
	Audit     []AuditEvent           `json:"audit"`
}

// CandidateSummary 用于列表接口。
type CandidateSummary struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	VersionCount int    `json:"version_count"`
	OpenConflict int    `json:"open_conflict"`
	UpdatedAt    string `json:"updated_at"`
}

package inspection

// Checkpoint 是一个需要巡检的检查点定义。
type Checkpoint struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Options []string `json:"options"`
}

// Photo 是巡检记录附带的照片，dataURL 为 base64 内嵌数据。
type Photo struct {
	Name     string `json:"name"`
	MimeType string `json:"mimeType"`
	DataURL  string `json:"dataURL"`
	Analysis string `json:"analysis,omitempty"`
	Model    string `json:"model,omitempty"`
}

// Record 是一条巡检结果。
type Record struct {
	ClientID    string  `json:"clientId"`
	Checkpoint  string  `json:"checkpoint"`
	Result      string  `json:"result"`
	Note        string  `json:"note"`
	Photos      []Photo `json:"photos"`
	CreatedAt   string  `json:"createdAt"`
	SubmittedAt string  `json:"submittedAt,omitempty"`
	ServerID    int64   `json:"serverId,omitempty"`
}

// State 是持久化到 JSON 文件的全部服务端状态。
type State struct {
	NextID  int64    `json:"nextId"`
	Records []Record `json:"records"`
}

// SubmitRequest 是客户端提交一条巡检记录的请求体。
type SubmitRequest struct {
	ClientID   string  `json:"clientId"`
	Checkpoint string  `json:"checkpoint"`
	Result     string  `json:"result"`
	Note       string  `json:"note"`
	Photos     []Photo `json:"photos"`
	CreatedAt  string  `json:"createdAt"`
}

// SubmitResponse 是提交成功后的响应。
type SubmitResponse struct {
	ServerID    int64  `json:"serverId"`
	ClientID    string `json:"clientId"`
	SubmittedAt string `json:"submittedAt"`
}

// AnalysisRequest 是本地 mock 模型的分析请求。
type AnalysisRequest struct {
	MimeType string `json:"mimeType"`
	DataURL  string `json:"dataURL"`
}

// AnalysisResponse 是本地 mock 模型的分析结果。
type AnalysisResponse struct {
	Analysis string `json:"analysis"`
	Model    string `json:"model"`
}

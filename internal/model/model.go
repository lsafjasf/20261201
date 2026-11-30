package model

// Feedback 是一条导入的用户反馈原文。
type Feedback struct {
	ID        string `json:"id"`
	Content   string `json:"content"`
	Source    string `json:"source,omitempty"`
	Sentiment string `json:"sentiment"` // positive | negative | neutral
	ClusterID string `json:"clusterId"` // 空字符串表示尚未聚类
	CreatedAt string `json:"createdAt"`
}

// Cluster 是一个反馈主题分组。
type Cluster struct {
	ID          string   `json:"id"`
	TopicKey    string   `json:"topicKey"`
	Name        string   `json:"name"`
	Ignored     bool     `json:"ignored"`
	FeedbackIDs []string `json:"feedbackIds"`
	CreatedAt   string   `json:"createdAt"`
	UpdatedAt   string   `json:"updatedAt"`
}

// Workspace 是持久化到 JSON 文件的完整工作台状态。
type Workspace struct {
	Version   int                  `json:"version"`
	Feedback  map[string]*Feedback `json:"feedback"`
	Clusters  map[string]*Cluster  `json:"clusters"`
	UpdatedAt string               `json:"updatedAt"`
}

// SentimentStat 是主题内的情绪分布。
type SentimentStat struct {
	Label    string `json:"label"`
	Positive int    `json:"positive"`
	Negative int    `json:"negative"`
	Neutral  int    `json:"neutral"`
}

// ClusterView 是返回给界面的主题视图，含聚合统计。
type ClusterView struct {
	ID             string        `json:"id"`
	TopicKey       string        `json:"topicKey"`
	Name           string        `json:"name"`
	Ignored        bool          `json:"ignored"`
	Count          int           `json:"count"`
	Percent        float64       `json:"percent"`
	Sentiment      SentimentStat `json:"sentiment"`
	Representative string        `json:"representative"`
	FeedbackIDs    []string      `json:"feedbackIds"`
}

// State 是 GET /api/state 的响应。
type State struct {
	Feedback     []*Feedback    `json:"feedback"`
	Clusters     []*ClusterView `json:"clusters"`
	Total        int            `json:"total"`
	IgnoredCount int            `json:"ignoredCount"`
	UpdatedAt    string         `json:"updatedAt"`
}

// RawFeedback 是导入接口接收的单条反馈。
type RawFeedback struct {
	Content string `json:"content"`
	Source  string `json:"source"`
}

package main

import "time"

const (
	categoryProduct     = "product"
	categoryProcess     = "process"
	categoryEnvironment = "environment"
)

type CategoryMeta struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Description string `json:"description"`
}

var categories = []CategoryMeta{
	{Key: categoryProduct, Label: "产品", Description: "商品质量、功能与包装"},
	{Key: categoryProcess, Label: "流程", Description: "物流、售后与服务流程"},
	{Key: categoryEnvironment, Label: "环境", Description: "门店、空间与现场体验"},
}

type Complaint struct {
	ID          string    `json:"id"`
	Customer    string    `json:"customer"`
	Channel     string    `json:"channel"`
	Content     string    `json:"content"`
	OccurredAt  time.Time `json:"occurred_at"`
	ImportedAt  time.Time `json:"imported_at"`
	Category    string    `json:"category"`
	ClusterKey  string    `json:"cluster_key"`
	TopicID     string    `json:"topic_id"`
	Source      string    `json:"source"`
	SourceLabel string    `json:"source_label"`
}

type Note struct {
	ID        string    `json:"id"`
	Content   string    `json:"content"`
	Author    string    `json:"author"`
	CreatedAt time.Time `json:"created_at"`
}

type Topic struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Summary     string    `json:"summary"`
	Category    string    `json:"category"`
	ClusterKeys []string  `json:"cluster_keys"`
	Keywords    []string  `json:"keywords"`
	Notes       []Note    `json:"notes"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	Manual      bool      `json:"manual"`
}

type ImportBatch struct {
	ID        string    `json:"id"`
	FileName  string    `json:"file_name"`
	Count     int       `json:"count"`
	CreatedAt time.Time `json:"created_at"`
}

type StoreData struct {
	Version    int           `json:"version"`
	Complaints []Complaint   `json:"complaints"`
	Topics     []Topic       `json:"topics"`
	Imports    []ImportBatch `json:"imports"`
}

type CaseView struct {
	ID          string    `json:"id"`
	Customer    string    `json:"customer"`
	Channel     string    `json:"channel"`
	Content     string    `json:"content"`
	OccurredAt  time.Time `json:"occurred_at"`
	SourceLabel string    `json:"source_label"`
}

type TopicView struct {
	ID             string     `json:"id"`
	Name           string     `json:"name"`
	Summary        string     `json:"summary"`
	Category       string     `json:"category"`
	Count          int        `json:"count"`
	Share          float64    `json:"share"`
	Trend          []int      `json:"trend"`
	Keywords       []string   `json:"keywords"`
	Representative []CaseView `json:"representative"`
	Cases          []CaseView `json:"cases,omitempty"`
	Notes          []Note     `json:"notes"`
	Manual         bool       `json:"manual"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

type CategoryStat struct {
	Key   string  `json:"key"`
	Label string  `json:"label"`
	Count int     `json:"count"`
	Share float64 `json:"share"`
}

type DashboardStats struct {
	Total       int            `json:"total"`
	Categories  []CategoryStat `json:"categories"`
	Topics      int            `json:"topics"`
	NewThisWeek int            `json:"new_this_week"`
}

type DashboardResponse struct {
	From       string         `json:"from"`
	To         string         `json:"to"`
	Stats      DashboardStats `json:"stats"`
	Topics     []TopicView    `json:"topics"`
	Categories []CategoryMeta `json:"categories"`
	LastImport *ImportBatch   `json:"last_import,omitempty"`
}

type TopicDetailResponse struct {
	Topic TopicView `json:"topic"`
}

type ImportRequest struct {
	FileName string `json:"file_name"`
	Content  string `json:"content"`
	Format   string `json:"format"`
}

type ImportResponse struct {
	Batch  ImportBatch `json:"batch"`
	Topics int         `json:"topics"`
	Added  int         `json:"added"`
}

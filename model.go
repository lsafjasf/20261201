package main

import "time"

// Contract 合同（本地 mock 数据）。
type Contract struct {
	ID        string `json:"id"`
	Customer  string `json:"customer"`
	Owner     string `json:"owner"` // 客户经理
	StartDate string `json:"startDate"`
	EndDate   string `json:"endDate"`
	Amount    int64  `json:"amount"` // 分
	Status    string `json:"status"` // active / expired
}

// RenewalPlan 续约计划，关联合同。
type RenewalPlan struct {
	ID         string `json:"id"`
	ContractID string `json:"contractId"`
	CreatedAt  string `json:"createdAt"`
}

// Task 续约任务，带依赖与来源。
type Task struct {
	ID         string   `json:"id"`
	PlanID     string   `json:"planId"`
	ContractID string   `json:"contractId"`
	Kind       string   `json:"kind"` // 任务类型，用于判重
	Title      string   `json:"title"`
	OffsetDays int      `json:"offsetDays"` // 相对合同到期日的偏移
	DueDate    string   `json:"dueDate"`
	DependsOn  []string `json:"dependsOn"` // 依赖的任务 ID
	Status     string   `json:"status"`    // blocked / pending / in_progress / done / cancelled
	Assignee   string   `json:"assignee"`
	Locked     bool     `json:"locked"`  // 人工锁定：不被自动移动/改派
	Sources    []string `json:"sources"` // 合并来源
}

// Event 审计日志。
type Event struct {
	Time    string `json:"time"`
	Type    string `json:"type"`
	Message string `json:"message"`
}

const (
	StatusBlocked    = "blocked"
	StatusPending    = "pending"
	StatusInProgress = "in_progress"
	StatusDone       = "done"
	StatusCancelled  = "cancelled"
)

func nowISO() string { return time.Now().Format(time.RFC3339) }

func addDays(date string, days int) string {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return date
	}
	return t.AddDate(0, 0, days).Format("2006-01-02")
}

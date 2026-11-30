package main

import "time"

// 商机阶段，顺序即推进方向
var StageOrder = []string{"初步接触", "需求确认", "方案报价", "商务谈判", "赢单"}

func stageIndex(stage string) int {
	for i, s := range StageOrder {
		if s == stage {
			return i
		}
	}
	return -1
}

// 信号维度
const (
	SigCommGap      = "comm_gap"      // 沟通间隔
	SigTodoOverdue  = "todo_overdue"  // 待办逾期
	SigStageRegress = "stage_regress" // 阶段回退
	SigFeedback     = "feedback"      // 客户反馈
)

var DimensionNames = map[string]string{
	SigCommGap:      "沟通间隔",
	SigTodoOverdue:  "待办逾期",
	SigStageRegress: "阶段回退",
	SigFeedback:     "客户反馈",
}

// 风险等级
const (
	LevelLow    = "low"
	LevelMedium = "medium"
	LevelHigh   = "high"
)

var LevelNames = map[string]string{
	LevelLow:    "低",
	LevelMedium: "中",
	LevelHigh:   "高",
}

func levelRank(level string) int {
	switch level {
	case LevelHigh:
		return 3
	case LevelMedium:
		return 2
	case LevelLow:
		return 1
	}
	return 0
}

// 信号状态
const (
	SigActive    = "active"    // 待确认
	SigConfirmed = "confirmed" // 销售已确认风险
	SigDisposed  = "disposed"  // 已处置
	SigDismissed = "dismissed" // 误报忽略
)

type StageChange struct {
	From string    `json:"from"`
	To   string    `json:"to"`
	At   time.Time `json:"at"`
}

type Opportunity struct {
	ID           string        `json:"id"`
	Name         string        `json:"name"`
	Customer     string        `json:"customer"`
	Owner        string        `json:"owner"`
	Amount       float64       `json:"amount"`
	Stage        string        `json:"stage"`
	StageHistory []StageChange `json:"stageHistory"`
	CreatedAt    time.Time     `json:"createdAt"`
}

// Signal 是一条风险信号，Level/Confidence/Reason 由本地 mock 模型评估得出
type Signal struct {
	ID         string    `json:"id"`
	OppID      string    `json:"oppId"`
	Type       string    `json:"type"`
	OccurredAt time.Time `json:"occurredAt"`
	Summary    string    `json:"summary"`
	Days       int       `json:"days,omitempty"`  // comm_gap: 未联系天数; todo_overdue: 逾期天数
	Count      int       `json:"count,omitempty"` // todo_overdue: 逾期待办数; stage_regress: 回退级数
	Text       string    `json:"text,omitempty"`  // feedback: 客户原话
	Level      string    `json:"level"`
	Confidence float64   `json:"confidence"`
	Reason     string    `json:"reason"`
	Status     string    `json:"status"`
}

// Disposition 是销售对信号的确认/处置记录
type Disposition struct {
	ID       string    `json:"id"`
	SignalID string    `json:"signalId"`
	OppID    string    `json:"oppId"`
	Action   string    `json:"action"` // confirm | dispose | dismiss
	Note     string    `json:"note"`
	By       string    `json:"by"`
	At       time.Time `json:"at"`
}

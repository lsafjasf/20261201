package model

import (
	"fmt"
	"time"

	"freshness/internal/domain"
)

// MockModel 是纯本地的占位模型：用确定性规则模拟模型输出，
// 不调用任何网络或外部推理服务，符合「规则与模型使用本地 mock」。
type MockModel struct{}

func New() *MockModel { return &MockModel{} }

// SuggestNextReview 根据引用次数与当前状态给出建议的下次复核间隔（天）。
// 引用越多、结论越稳，复核间隔越长；可能过期的条目尽快复核。
func (m *MockModel) SuggestNextReview(entry domain.Entry, status string, now time.Time) time.Time {
	days := 180
	switch {
	case status == domain.StatusStale:
		days = 30
	case status == domain.StatusReview:
		days = 60
	case entry.CitationCount >= 20:
		days = 365
	case entry.CitationCount >= 8:
		days = 240
	case entry.CitationCount <= 3:
		days = 120
	}
	return now.AddDate(0, 0, days)
}

// Explain 生成一段确定性的本地解释文本，模拟模型的自然语言摘要。
func (m *MockModel) Explain(entry domain.Entry, ev domain.Evaluation) string {
	label := map[string]string{
		domain.StatusFresh:  "最新",
		domain.StatusReview: "待复核",
		domain.StatusStale:  "可能过期",
	}[ev.Status]

	head := fmt.Sprintf("本地 mock 模型结论：条目《%s》当前为「%s」，自动评分 %d。", entry.Title, label, ev.Score)

	var trigger string
	switch ev.Trigger {
	case domain.TriggerSourceDrift:
		trigger = "检测到来源版本漂移，结论已被强制重开，优先级最高。"
	case domain.TriggerManual:
		trigger = "存在有效期内的人工确认，其判定优先于自动评分。"
	default:
		trigger = "无更高优先级信号，采用自动规则评分。"
	}

	cite := fmt.Sprintf("该条目被引用 %d 次；引用越多，结论可信度越高。", entry.CitationCount)
	return head + trigger + cite
}

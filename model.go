package main

import "time"

// 跟进邮件状态
const (
	StatusDraft   = "draft"   // 草稿已生成，待发送
	StatusSending = "sending" // 发送中（防止重复点击）
	StatusSent    = "sent"    // 发送成功
	StatusFailed  = "failed"  // 发送失败，可人工重试
)

// 最终来源
const (
	SourceAuto   = "auto"   // 系统自动发送
	SourceManual = "manual" // 人工发送/重试
)

type Contact struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

type Customer struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Timezone string    `json:"timezone"` // IANA 时区，如 Asia/Shanghai
	Contacts []Contact `json:"contacts"`
}

type Quote struct {
	ID         string    `json:"id"`
	CustomerID string    `json:"customer_id"`
	Title      string    `json:"title"`
	Amount     float64   `json:"amount"`
	Currency   string    `json:"currency"`
	ValidUntil time.Time `json:"valid_until"` // 报价有效期
	CreatedAt  time.Time `json:"created_at"`
}

// FollowUp 跟进记录（提醒 + 草稿 + 发送记录 一体）
type FollowUp struct {
	ID         string     `json:"id"`
	QuoteID    string     `json:"quote_id"`
	CustomerID string     `json:"customer_id"`
	Round      int        `json:"round"` // 第几轮跟进
	Status     string     `json:"status"`
	Source     string     `json:"source"` // 最终来源：auto / manual
	Subject    string     `json:"subject"`
	Body       string     `json:"body"` // 失败时保留原文
	ToEmail    string     `json:"to_email"`
	RemindAt   time.Time  `json:"remind_at"` // 联系提醒时间
	CreatedAt  time.Time  `json:"created_at"`
	SentAt     *time.Time `json:"sent_at,omitempty"`
	LastError  string     `json:"last_error,omitempty"`
	Attempts   int        `json:"attempts"`
}

type Data struct {
	Quotes    []Quote    `json:"quotes"`
	Customers []Customer `json:"customers"`
	FollowUps []FollowUp `json:"followups"`
}

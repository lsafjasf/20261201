package main

import (
	"errors"
	"fmt"
	"strings"
)

// ---------- 本地 mock：模型接口 ----------

// ModelClient 生成跟进邮件草稿。生产环境可替换为真实模型 API。
type ModelClient interface {
	DraftFollowUp(q *Quote, c *Customer, round int) (subject, body string, err error)
}

type MockModel struct{}

func (MockModel) DraftFollowUp(q *Quote, c *Customer, round int) (string, string, error) {
	contactName := "您好"
	if len(c.Contacts) > 0 {
		contactName = c.Contacts[0].Name + " 您好"
	}
	subject := fmt.Sprintf("【报价跟进】%s 报价即将到期（第 %d 次提醒）", q.Title, round)
	body := fmt.Sprintf(
		"%s，\n\n贵司的报价「%s」（金额 %.2f %s）将于 %s 到期。\n"+
			"如需延期或调整方案，请随时回复本邮件，我们将优先为您处理。\n\n祝好\n销售团队",
		contactName, q.Title, q.Amount, q.Currency,
		q.ValidUntil.Format("2006-01-02 15:04"),
	)
	return subject, body, nil
}

// ---------- 本地 mock：邮件接口 ----------

// Mailer 发送邮件。生产环境可替换为 SMTP / 邮件服务商 SDK。
type Mailer interface {
	Send(to, subject, body string) error
}

// MockMailer 本地 mock：收件人域名或地址含 "fail" 时模拟发送失败，
// 用于演示失败保留原文与人工重试流程。
type MockMailer struct {
	Sent      []SentMail
	ForceFail map[string]bool // 测试用：强制指定地址失败
}

type SentMail struct {
	To      string `json:"to"`
	Subject string `json:"subject"`
	Body    string `json:"body"`
}

func (m *MockMailer) Send(to, subject, body string) error {
	if to == "" {
		return errors.New("收件人为空")
	}
	if strings.Contains(to, "fail") {
		return fmt.Errorf("mock 邮件网关拒绝投递: %s 邮箱不可达", to)
	}
	if m.ForceFail[to] {
		return fmt.Errorf("mock 邮件网关临时故障: %s", to)
	}
	m.Sent = append(m.Sent, SentMail{To: to, Subject: subject, Body: body})
	return nil
}

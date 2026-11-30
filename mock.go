package main

import "fmt"

type MockModel struct{}

func NewMockModel() *MockModel { return &MockModel{} }

func (m *MockModel) Generate(ticket *Ticket, field string, run int) string {
	switch field {
	case fieldSummary:
		return fmt.Sprintf(
			"客户%s反馈「%s」。涉及两笔年度会员重复扣款，客户希望今日完成退款，并确认会员有效期不会缩短。",
			ticket.Customer.Name, ticket.Subject,
		)
	case fieldSuggestion:
		return fmt.Sprintf(
			"1. 核验订单 202611290083 / 202611290091 的支付流水与支付状态。\n"+
				"2. 确认会员权益是否重复计入，保留一笔有效年费。\n"+
				"3. 对确认的重复扣款发起原路退回，并登记退款单号。\n"+
				"4. 校验会员到期日后，向%s同步结果与新的到期时间。",
			ticket.Customer.Name,
		)
	case fieldReply:
		return fmt.Sprintf(
			"%s您好，感谢您的耐心等待。我们已核对两笔 ¥288 的年度会员扣款，正在为您处理重复扣款退回，并同步校验会员权益。退款不会影响您的会员有效期，处理完成后会第一时间同步退款单号与新的到期日。",
			ticket.Customer.Name,
		)
	default:
		return ""
	}
}

package main

import (
	"fmt"
	"strings"
)

// Summarize 是本地 mock 模型：用确定性规则从对话中抽取三栏摘要，
// 不调用任何外部模型服务。每条摘要记录来源消息 ID，便于前端回溯原文。
func Summarize(c Conversation) Summary {
	sum := Summary{ConversationID: c.ID}
	seq := 0
	nextID := func(prefix string) string {
		seq++
		return fmt.Sprintf("%s-%d", prefix, seq)
	}

	for i, m := range c.Messages {
		text := strings.TrimSpace(m.Text)
		if text == "" {
			continue
		}
		switch {
		case m.Sender == "customer" && isRequest(text):
			sum.Requests = append(sum.Requests, SummaryItem{
				ID: nextID("req"), Text: shorten(text), Sources: []string{m.ID},
			})
		case isConfirmation(m.Sender, text):
			src := []string{m.ID}
			if i > 0 {
				src = append([]string{c.Messages[i-1].ID}, src...)
			}
			sum.Confirmed = append(sum.Confirmed, SummaryItem{
				ID: nextID("conf"), Text: shorten(text), Sources: src,
			})
		case isPending(m.Sender, text):
			sum.Pending = append(sum.Pending, SummaryItem{
				ID: nextID("pend"), Text: shorten(text), Sources: []string{m.ID},
			})
		}
	}

	// 兜底：保证三栏不为空，方便客服在此基础上编辑。
	if len(sum.Requests) == 0 {
		if m, ok := firstBySender(c.Messages, "customer"); ok {
			sum.Requests = append(sum.Requests, SummaryItem{
				ID: nextID("req"), Text: shorten(m.Text), Sources: []string{m.ID},
			})
		}
	}
	if len(sum.Pending) == 0 {
		if m, ok := lastBySender(c.Messages, "customer"); ok {
			sum.Pending = append(sum.Pending, SummaryItem{
				ID: nextID("pend"), Text: "待跟进：" + shorten(m.Text), Sources: []string{m.ID},
			})
		}
	}
	return sum
}

var requestKeywords = []string{"我要", "我想", "我需要", "请帮我", "希望", "投诉", "申请", "要求", "退款", "退货", "换货", "维修", "开发票"}

func isRequest(text string) bool {
	for _, k := range requestKeywords {
		if strings.Contains(text, k) {
			return true
		}
	}
	return false
}

var confirmKeywords = []string{"已确认", "确认无误", "核对无误", "信息无误", "好的，确认", "没问题", "已核实", "已为您登记", "已为您备注"}

func isConfirmation(sender, text string) bool {
	for _, k := range confirmKeywords {
		if strings.Contains(text, k) {
			return true
		}
	}
	return sender == "customer" && (text == "好的" || text == "确认" || text == "是的" || text == "对")
}

var pendingKeywords = []string{"还没", "仍未", "什么时候", "多久", "怎么办", "如何解决", "催一下", "尽快", "一直收不到"}

func isPending(sender, text string) bool {
	if strings.Contains(text, "？") || strings.Contains(text, "?") {
		return true
	}
	for _, k := range pendingKeywords {
		if strings.Contains(text, k) {
			return true
		}
	}
	return false
}

func firstBySender(msgs []Message, sender string) (Message, bool) {
	for _, m := range msgs {
		if m.Sender == sender {
			return m, true
		}
	}
	return Message{}, false
}

func lastBySender(msgs []Message, sender string) (Message, bool) {
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Sender == sender {
			return msgs[i], true
		}
	}
	return Message{}, false
}

func shorten(text string) string {
	const max = 80
	r := []rune(text)
	if len(r) <= max {
		return text
	}
	return string(r[:max]) + "…"
}

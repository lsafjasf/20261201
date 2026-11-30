package main

import "time"

func seedData() *Data {
	now := time.Now().UTC()
	chenxia := Agent{ID: "chenxia", Name: "陈夏", Initials: "陈", Role: "售后专员", Color: "#4f46e5"}
	linqiao := Agent{ID: "linqiao", Name: "林乔", Initials: "林", Role: "会员支持", Color: "#0f766e"}
	copilot := Agent{ID: "copilot", Name: "Relay Copilot", Initials: "AI", Role: "AI 助手", Color: "#2563eb"}

	ticket := &Ticket{
		ID:        "T-2026-1842",
		Subject:   "年度会员续费重复扣款，权益未到账",
		Customer:  Customer{Name: "周岚", Initials: "周", Email: "zhoulan@example.com", Tier: "年度会员"},
		Priority:  "urgent",
		Status:    "open",
		Channel:   "在线客服",
		CreatedAt: now.Add(-42 * time.Minute),
		UpdatedAt: now.Add(-6 * time.Minute),
		Messages: []Message{
			{ID: "m1", Author: "周岚", Role: "customer", Body: "你好，我昨天续费年度会员时银行卡被扣了两次，每笔 288 元。但会员页面还是显示 3 天后到期。", CreatedAt: now.Add(-42 * time.Minute)},
			{ID: "m2", Author: "陈夏", Role: "agent", Body: "收到，我先帮您核对支付流水和会员权益，请稍等。", CreatedAt: now.Add(-37 * time.Minute)},
			{ID: "m3", Author: "周岚", Role: "customer", Body: "两笔订单号分别是 202611290083 和 202611290091。今天能处理好吗？我下午还要续团队席位。", CreatedAt: now.Add(-18 * time.Minute)},
			{ID: "m4", Author: "周岚", Role: "customer", Body: "另外请确认一下，退款后我的会员时间不会少吧？", CreatedAt: now.Add(-6 * time.Minute)},
		},
		Replies: []TicketReply{},
	}

	summary := &FieldVersion{
		ID: "summary-v1", Field: fieldSummary, Number: 1,
		Value:      "客户周岚反馈年度会员续费发生两笔同金额扣款（各 ¥288），且账户权益仍显示「即将到期」。客户要求今日内完成退款并恢复会员时长。",
		Source:     Source{Type: "ai", Label: "本地 Mock 模型", Model: "relay-mock-copilot-v1"},
		Author:     copilot,
		CreatedAt:  now.Add(-15 * time.Minute),
		ChangeKind: "generated",
	}
	suggestion := &FieldVersion{
		ID: "suggestion-v1", Field: fieldSuggestion, Number: 1,
		Value:      "1. 核对订单 202611290083 与 202611290091 的支付流水，确认是否存在重复扣款。\n2. 比对会员权益流水，确认两笔支付是否重复计入有效期。\n3. 若确认重复扣款，发起原路退回，并保留一笔有效年费。\n4. 将退款单号与会员到期日写入服务记录，再向客户同步处理结果。",
		Source:     Source{Type: "ai", Label: "本地 Mock 模型", Model: "relay-mock-copilot-v1"},
		Author:     copilot,
		CreatedAt:  now.Add(-15 * time.Minute),
		ChangeKind: "generated",
	}
	reply := &FieldVersion{
		ID: "reply-v1", Field: fieldReply, Number: 1,
		Value:      "周岚您好，已收到您的反馈。我们已核对到两笔 ¥288 的年度会员扣款，正在为您加急处理重复扣款退回，并同步校验会员权益。预计今日 18:00 前给您处理结果，会员有效期不会因退款受到影响，感谢您的耐心等待。",
		Source:     Source{Type: "ai", Label: "本地 Mock 模型", Model: "relay-mock-copilot-v1"},
		Author:     copilot,
		CreatedAt:  now.Add(-15 * time.Minute),
		ChangeKind: "generated",
	}
	suggestionV2 := &FieldVersion{
		ID: "suggestion-v2-a01", Field: fieldSuggestion, Number: 2,
		Value:      "1. 核对订单 202611290083 与 202611290091 的支付流水，确认两笔扣款是否均已入账。\n2. 检查支付渠道是否已自动冲正；未冲正则发起原路退回，只保留一笔有效年费。\n3. 核对会员权益流水，确保退款后有效期仍覆盖当前周期。\n4. 将退款单号、会员到期日和客户确认记录写入工单。",
		Source:     Source{Type: "agent", Label: "客服编辑"},
		Author:     chenxia,
		CreatedAt:  now.Add(-4 * time.Minute),
		ChangeKind: "edit",
		BasedOn:    suggestion.ID,
	}
	suggestionV3 := &FieldVersion{
		ID: "suggestion-v3-b02", Field: fieldSuggestion, Number: 3,
		Value:      "1. 先告知客户退款预计 1–3 个工作日到账，避免作出即时到账承诺。\n2. 核对两笔订单与会员权益，确认重复扣款后发起原路退回。\n3. 保留一笔年度会员费用，并补齐因支付异常造成的权益空档。\n4. 处理完成后回访客户，确认退款到账与会员到期日。",
		Source:     Source{Type: "agent", Label: "客服编辑"},
		Author:     linqiao,
		CreatedAt:  now.Add(-2 * time.Minute),
		ChangeKind: "conflict",
		BasedOn:    suggestion.ID,
		ConflictID: "cf-seed-suggestion",
	}
	conflict := &Conflict{
		ID: "cf-seed-suggestion", Field: fieldSuggestion,
		BaseVersionID: suggestion.ID, ActiveVersionID: suggestionV2.ID,
		IncomingVersionID: suggestionV3.ID, Status: "open",
		CreatedBy: linqiao, CreatedAt: now.Add(-2 * time.Minute),
	}

	draft := &Draft{
		TicketID: ticket.ID,
		Revision: 3,
		Fields: map[string]*FieldState{
			fieldSummary:    {ActiveVersionID: summary.ID, Versions: []*FieldVersion{summary}},
			fieldSuggestion: {ActiveVersionID: suggestionV2.ID, Versions: []*FieldVersion{suggestion, suggestionV2, suggestionV3}},
			fieldReply:      {ActiveVersionID: reply.ID, Versions: []*FieldVersion{reply}},
		},
		Conflicts: []*Conflict{conflict},
		UpdatedAt: now.Add(-2 * time.Minute),
	}

	return &Data{
		SchemaVersion: 1,
		Agents:        []Agent{chenxia, linqiao},
		Tickets:       []*Ticket{ticket},
		Drafts:        map[string]*Draft{ticket.ID: draft},
		Snapshots:     map[string][]*Snapshot{ticket.ID: {}},
		Mutations:     map[string]MutationRecord{},
	}
}

func seedCopilot() Agent {
	return Agent{ID: "copilot", Name: "Relay Copilot", Initials: "AI", Role: "AI 助手", Color: "#2563eb"}
}

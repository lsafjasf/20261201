package store

import "time"

func extraTickets(base time.Time) []*Ticket {
	msg := func(day, hour, min int, role, author, content string) Message {
		return Message{
			Role:      role,
			Author:    author,
			Content:   content,
			CreatedAt: base.AddDate(0, 0, day).Add(time.Duration(hour)*time.Hour + time.Duration(min)*time.Minute),
		}
	}

	t3 := &Ticket{
		ID: "TK-0003", Subject: "企业专线开通进度催促，涉及合同约定时限",
		Customer: "客户-恒远科技(企业)", Category: "专线业务", Priority: "高",
		Status: "待处理", Assignee: "客服-赵琳", CreatedAt: base.Add(4 * time.Hour), UpdatedAt: base.Add(8 * time.Hour),
		Messages: []Message{
			msg(0, 13, 1, "customer", "恒远科技-行政王经理", "我们签的企业专线合同约定本周四前完成开通，现在还没有任何工程师联系我们，办公区下周一要搬入。"),
			msg(0, 13, 5, "agent", "客服-赵琳", "王经理您好，我马上核查专线工单流转情况，17点前给您明确的开通排期。"),
			msg(0, 13, 22, "customer", "恒远科技-行政王经理", "如果不能按期交付，按合同条款你们要承担违约金，我们也会考虑后续合作的风险。"),
			msg(0, 16, 40, "agent", "客服-赵琳", "专线资源协调需要政企组对接，建议升级给政企专家，务必明天12点前回复客户排期。"),
		},
	}

	t4 := &Ticket{
		ID: "TK-0004", Subject: "账号疑似被盗用产生异常套餐变更",
		Customer: "客户-周先生", Category: "账号安全", Priority: "紧急",
		Status: "待处理", Assignee: "客服-孙倩", CreatedAt: base.Add(6 * time.Hour), UpdatedAt: base.Add(9 * time.Hour),
		Messages: []Message{
			msg(0, 15, 30, "customer", "周先生", "我收到短信说套餐被改成了高价套餐，还加了两个陌生副号，操作不是我本人做的，怀疑账号被盗。"),
			msg(0, 15, 34, "agent", "客服-孙倩", "请您先不要担心，我会先核查变更记录并对账号做保护性限制，防止进一步损失。"),
			msg(0, 15, 48, "customer", "周先生", "我担心个人信息泄露被用于其他用途，要求今天内回滚套餐并给我一个安全排查结论。"),
			msg(0, 15, 55, "agent", "客服-孙倩", "我承诺今天20点前完成套餐回滚并回电告知副号处置结果，安全核查需要安全组专家接手。"),
		},
	}
	return []*Ticket{t3, t4}
}

func seedHandovers(base time.Time, tickets ...*Ticket) []*Handover {
	t1, t2 := tickets[0], tickets[1]
	accepted := base.Add(6 * time.Hour)
	return []*Handover{
		{
			ID: "HO-0001", TicketID: t1.ID, TicketSubject: t1.Subject,
			Customer: t1.Customer, Priority: t1.Priority, Category: t1.Category,
			FromAgent: "客服-王敏", ToAgent: "技术专家-李工",
			Reason: "片区光衰异常需现场排障，客户有升级投诉与赔偿诉求",
			Status: "accepted",
			Draft: HandoverDraft{
				Summary: "工单《家庭宽带连续断网 48 小时，客户要求赔偿》（网络故障/紧急）含 6 条对话，升级原因：片区光衰异常需现场排障。",
				Risks: []string{
					"你们这是违约行为，如果今天还处理不好，我就去工信部投诉，并且要求按合同赔偿这两天的损失。",
					"18点前必须有人联系我，否则我会联系律师发函，也会向12315投诉。",
				},
				Commitments: []string{
					"我承诺今天18点前安排维修工程师上门，并在15点前给您回电同步进展。",
				},
				NextActions: []string{
					"15点前完成首次回电，同步上门维修排期",
					"18点前安排工程师上门排查光衰问题",
					"统一赔偿口径，避免一线先行承诺金额",
				},
			},
			Revisions: []Revision{
				{At: base.Add(2 * time.Hour), Editor: "客服-王敏", Action: "generate",
					Note: "系统根据对话历史自动生成交接说明"},
				{At: base.Add(5*time.Hour + 30*time.Minute), Editor: "技术专家-李工", Action: "update",
					Note: "补充维修排期与赔偿口径注意事项"},
			},
			CreatedAt:  base.Add(2 * time.Hour),
			AcceptedAt: &accepted,
		},
		{
			ID: "HO-0002", TicketID: t2.ID, TicketSubject: t2.Subject,
			Customer: t2.Customer, Priority: t2.Priority, Category: t2.Category,
			FromAgent: "客服-陈晨", ToAgent: "账单专员-吴迪",
			Reason: "重复扣费退款需审批，且需排查计费系统根因",
			Status: "pending",
			Draft: HandoverDraft{
				Summary: "工单《话费账单重复扣费，客户申请退款》（计费争议/高）含 6 条对话，升级原因：重复扣费退款需审批。",
				Risks: []string{
					"如果超时没到账我会继续投诉，也请你们排查为什么会重复扣费。",
				},
				Commitments: []string{
					"我承诺3个工作日内将58元原路退回，并额外补偿20元话费，到账后给您短信确认。",
				},
				NextActions: []string{
					"3个工作日内完成58元原路退款审批",
					"同步安排20元话费补偿并短信通知到账",
					"排查增值业务重复扣费的系统根因",
				},
			},
			Revisions: []Revision{
				{At: base.Add(4 * time.Hour), Editor: "客服-陈晨", Action: "generate",
					Note: "系统根据对话历史自动生成交接说明"},
			},
			CreatedAt: base.Add(4 * time.Hour),
		},
	}
}

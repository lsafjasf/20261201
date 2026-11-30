package store

import "time"

// Seed 在数据文件不存在时写入演示工单与交接记录。
func Seed(path string) error {
	s, err := Open(path)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.db.Tickets) > 0 {
		return nil
	}
	base := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	msg := func(day, hour, min int, role, author, content string) Message {
		return Message{
			ID:        "",
			Role:      role,
			Author:    author,
			Content:   content,
			CreatedAt: base.AddDate(0, 0, day).Add(time.Duration(hour)*time.Hour + time.Duration(min)*time.Minute),
		}
	}

	t1 := &Ticket{
		ID: "TK-0001", Subject: "家庭宽带连续断网 48 小时，客户要求赔偿",
		Customer: "客户-张先生", Category: "网络故障", Priority: "紧急",
		Status: "处理中", Assignee: "客服-王敏", CreatedAt: base, UpdatedAt: base.Add(3 * time.Hour),
		Messages: []Message{
			msg(0, 9, 5, "customer", "张先生", "我家宽带已经断网两天了，客服电话打了三次都没解决，严重影响我在家办公，造成了实际损失。"),
			msg(0, 9, 8, "agent", "客服-王敏", "非常抱歉给您带来不便，我马上为您核实线路状态，请稍等。"),
			msg(0, 9, 12, "customer", "张先生", "你们这是违约行为，如果今天还处理不好，我就去工信部投诉，并且要求按合同赔偿这两天的损失。"),
			msg(0, 9, 15, "agent", "客服-王敏", "已查到您所在片区存在光衰异常，我承诺今天18点前安排维修工程师上门，并在15点前给您回电同步进展。"),
			msg(0, 9, 18, "customer", "张先生", "我再相信你们一次，18点前必须有人联系我，否则我会联系律师发函，也会向12315投诉。"),
			msg(0, 14, 40, "agent", "客服-王敏", "维修单已派给技术组，客户情绪激动，需要技术专家接手跟进上门排障与赔偿口径。"),
		},
	}

	t2 := &Ticket{
		ID: "TK-0002", Subject: "话费账单重复扣费，客户申请退款",
		Customer: "客户-李女士", Category: "计费争议", Priority: "高",
		Status: "处理中", Assignee: "客服-陈晨", CreatedAt: base.Add(2 * time.Hour), UpdatedAt: base.Add(5 * time.Hour),
		Messages: []Message{
			msg(0, 11, 2, "customer", "李女士", "我这个月的视频会员增值业务被扣了两次费，一共58元，账单截图已经发到你们客服邮箱了。"),
			msg(0, 11, 6, "agent", "客服-陈晨", "已收到您的截图，我先核实扣费记录，确认重复后会为您发起退款。"),
			msg(0, 11, 20, "customer", "李女士", "之前也出现过类似问题，我对系统计费准确性很不满，这次必须给一个明确答复。"),
			msg(0, 11, 25, "agent", "客服-陈晨", "核实确实存在重复扣费，我承诺3个工作日内将58元原路退回，并额外补偿20元话费，到账后给您短信确认。"),
			msg(0, 11, 30, "customer", "李女士", "可以，但如果超时没到账我会继续投诉，也请你们排查为什么会重复扣费。"),
			msg(0, 15, 10, "agent", "客服-陈晨", "退款审批需要账单专员接手，麻烦跟进退款时效和重复扣费根因排查。"),
		},
	}

	s.db.Tickets = append([]*Ticket{t1, t2}, extraTickets(base)...)
	s.db.SeqTicket = len(s.db.Tickets)
	s.db.Handovers = seedHandovers(base, t1, t2)
	s.db.SeqHand = len(s.db.Handovers)
	return s.persistLocked()
}

package main

import "time"

// seedData 构造演示数据：包含信号冲突、阶段回退等典型场景。
func seedData() Data {
	now := time.Now()
	daysAgo := func(n int) time.Time { return now.AddDate(0, 0, -n) }

	opps := []Opportunity{
		{
			ID: "opp-0001", Name: "星辰集团 CRM 扩容", Customer: "星辰集团",
			Owner: "王销售", Amount: 860000, Stage: "商务谈判",
			CreatedAt: daysAgo(60),
			StageHistory: []StageChange{
				{From: "初步接触", To: "需求确认", At: daysAgo(50)},
				{From: "需求确认", To: "方案报价", At: daysAgo(35)},
				{From: "方案报价", To: "商务谈判", At: daysAgo(20)},
			},
		},
		{
			ID: "opp-0002", Name: "蓝鲸物流调度系统", Customer: "蓝鲸物流",
			Owner: "李销售", Amount: 420000, Stage: "方案报价",
			CreatedAt: daysAgo(45),
			StageHistory: []StageChange{
				{From: "初步接触", To: "需求确认", At: daysAgo(30)},
				{From: "需求确认", To: "方案报价", At: daysAgo(12)},
			},
		},
		{
			ID: "opp-0003", Name: "晨曦医疗数据中台", Customer: "晨曦医疗",
			Owner: "王销售", Amount: 1250000, Stage: "需求确认",
			CreatedAt: daysAgo(40),
			StageHistory: []StageChange{
				{From: "初步接触", To: "需求确认", At: daysAgo(25)},
				{From: "需求确认", To: "方案报价", At: daysAgo(10)},
				{From: "方案报价", To: "需求确认", At: daysAgo(6)},
			},
		},
	}

	// 信号：OccurredAt 各不相同，用于验证按发生时间排序与新旧冲突并列。
	signals := []Signal{
		{ID: "sig-0001", OppID: "opp-0001", Type: SigCommGap, OccurredAt: daysAgo(2),
			Summary: "已 25 天未与关键决策人沟通", Days: 25, Status: SigActive},
		{ID: "sig-0002", OppID: "opp-0001", Type: SigFeedback, OccurredAt: daysAgo(15),
			Summary: "客户反馈：预算可能被砍", Text: "内部在讨论预算砍半，明年再说", Status: SigActive},
		{ID: "sig-0003", OppID: "opp-0001", Type: SigFeedback, OccurredAt: daysAgo(1),
			Summary: "客户反馈：新 CTO 认可方案", Text: "新 CTO 对方案很满意，希望下周推进签约", Status: SigActive},
		{ID: "sig-0004", OppID: "opp-0002", Type: SigTodoOverdue, OccurredAt: daysAgo(3),
			Summary: "3 项关键待办逾期 9 天", Days: 9, Count: 3, Status: SigActive},
		{ID: "sig-0005", OppID: "opp-0002", Type: SigCommGap, OccurredAt: daysAgo(1),
			Summary: "已 12 天未与客户沟通", Days: 12, Status: SigActive},
		{ID: "sig-0006", OppID: "opp-0003", Type: SigStageRegress, OccurredAt: daysAgo(6),
			Summary: "阶段从「方案报价」回退到「需求确认」", Count: 1, Status: SigActive},
		{ID: "sig-0007", OppID: "opp-0003", Type: SigFeedback, OccurredAt: daysAgo(4),
			Summary: "客户反馈：担心实施周期", Text: "项目可能要推迟到下半年", Status: SigActive},
	}

	// 预评分，与运行时 AddSignal 走同一 mock 模型。
	m := MockModel{}
	for i := range signals {
		v := m.Evaluate(&signals[i])
		signals[i].Level, signals[i].Confidence, signals[i].Reason = v.Level, v.Confidence, v.Reason
	}

	return Data{
		Opportunities: opps,
		Signals:       signals,
		Dispositions: []Disposition{
			{ID: "dis-0001", SignalID: "sig-0004", OppID: "opp-0002", Action: "confirm",
				Note: "已联系客户补齐方案材料，本周五前提交", By: "李销售", At: daysAgo(2)},
		},
		Seq: 7,
	}
}

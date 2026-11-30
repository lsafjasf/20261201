package main

func seedState() State {
	return State{
		Accounts: []Account{
			{ID: "acct-1", Name: "恒宇制造", Industry: "装备制造", Tier: "A", Owner: "王琳"},
			{ID: "acct-2", Name: "蓝湾零售集团", Industry: "连锁零售", Tier: "B", Owner: "陈默"},
			{ID: "acct-3", Name: "星桥物流", Industry: "供应链物流", Tier: "A", Owner: "王琳"},
		},
		Opportunities: []Opportunity{
			{ID: "opp-1", AccountID: "acct-1", Name: "MES 系统二期扩容", Stage: "方案报价", Amount: 860000, CloseDate: "2026-12-20"},
			{ID: "opp-2", AccountID: "acct-1", Name: "设备预测性维护试点", Stage: "需求确认", Amount: 240000, CloseDate: "2027-01-31"},
			{ID: "opp-3", AccountID: "acct-1", Name: "老系统维保续约", Stage: "已赢单", Amount: 120000, CloseDate: "2026-10-15"},
			{ID: "opp-4", AccountID: "acct-2", Name: "门店收银中台改造", Stage: "商务谈判", Amount: 1500000, CloseDate: "2026-12-28"},
			{ID: "opp-5", AccountID: "acct-2", Name: "会员数据分析服务", Stage: "需求确认", Amount: 380000, CloseDate: "2027-02-15"},
			{ID: "opp-6", AccountID: "acct-3", Name: "运输调度平台采购", Stage: "方案报价", Amount: 720000, CloseDate: "2026-12-18"},
		},
		Contacts: []ContactRecord{
			{ID: "ct-1", AccountID: "acct-1", Channel: "现场拜访", With: "信息部 刘工", Summary: "确认二期扩容范围，对方关注与现有 PLC 的集成周期。", At: "2026-11-24"},
			{ID: "ct-2", AccountID: "acct-1", Channel: "电话", With: "采购 赵经理", Summary: "预算已批，要求本周内提供正式报价与付款条款。", At: "2026-11-28"},
			{ID: "ct-3", AccountID: "acct-2", Channel: "视频会议", With: "CIO 孙总", Summary: "对中台方案整体认可，要求补充双十一压测数据。", At: "2026-11-26"},
			{ID: "ct-4", AccountID: "acct-2", Channel: "邮件", With: "IT 架构师 周磊", Summary: "提出与现有 ERP 对接的三个接口问题，待我方答复。", At: "2026-11-29"},
			{ID: "ct-5", AccountID: "acct-3", Channel: "现场拜访", With: "运营总监 吴总", Summary: "调度平台需覆盖冷链线路，关注异常告警时效。", At: "2026-11-20"},
		},
		Tasks: []Task{
			{ID: "task-1", AccountID: "acct-1", Title: "发送 MES 二期正式报价单", Due: "2026-12-02", Done: false},
			{ID: "task-2", AccountID: "acct-1", Title: "整理 PLC 集成周期说明文档", Due: "2026-12-05", Done: false},
			{ID: "task-3", AccountID: "acct-1", Title: "维保续约发票开具", Due: "2026-11-10", Done: true},
			{ID: "task-4", AccountID: "acct-2", Title: "补充双十一压测报告", Due: "2026-12-03", Done: false},
			{ID: "task-5", AccountID: "acct-2", Title: "答复 ERP 接口三个问题", Due: "2026-12-04", Done: false},
			{ID: "task-6", AccountID: "acct-3", Title: "输出冷链线路覆盖方案", Due: "2026-12-06", Done: false},
		},
		Briefs: map[string]Brief{},
	}
}

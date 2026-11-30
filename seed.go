package main

import "time"

// seedData 首次启动时生成演示数据：
// 覆盖 正常客户 / 无联系人客户 / 会触发发送失败的客户。
func seedData(now time.Time) Data {
	return Data{
		Customers: []Customer{
			{
				ID: "c1", Name: "上海云启科技", Timezone: "Asia/Shanghai",
				Contacts: []Contact{{Name: "王磊", Email: "wanglei@yunqi.example"}},
			},
			{
				ID: "c2", Name: "Berlin Nord GmbH", Timezone: "Europe/Berlin",
				Contacts: []Contact{{Name: "Anna", Email: "anna@nord.example"}},
			},
			{
				ID: "c3", Name: "无联系人客户", Timezone: "Asia/Shanghai",
				Contacts: nil,
			},
			{
				ID: "c4", Name: "故障演示客户", Timezone: "America/New_York",
				Contacts: []Contact{{Name: "Bob", Email: "bob@fail.example"}},
			},
		},
		Quotes: []Quote{
			{ID: "q1", CustomerID: "c1", Title: "年度软件订阅", Amount: 128000, Currency: "CNY",
				ValidUntil: now.Add(48 * time.Hour), CreatedAt: now.Add(-240 * time.Hour)},
			{ID: "q2", CustomerID: "c2", Title: "硬件采购批次 A", Amount: 56000, Currency: "EUR",
				ValidUntil: now.Add(72 * time.Hour), CreatedAt: now.Add(-168 * time.Hour)},
			{ID: "q3", CustomerID: "c3", Title: "咨询服务包", Amount: 30000, Currency: "CNY",
				ValidUntil: now.Add(24 * time.Hour), CreatedAt: now.Add(-96 * time.Hour)},
			{ID: "q4", CustomerID: "c4", Title: "海外物流方案", Amount: 42000, Currency: "USD",
				ValidUntil: now.Add(48 * time.Hour), CreatedAt: now.Add(-120 * time.Hour)},
			{ID: "q5", CustomerID: "c1", Title: "远期扩容方案", Amount: 200000, Currency: "CNY",
				ValidUntil: now.Add(30 * 24 * time.Hour), CreatedAt: now},
		},
		FollowUps: []FollowUp{},
	}
}

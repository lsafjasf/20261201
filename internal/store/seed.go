package store

import "time"

func seedData() Data {
	draft := Draft{
		ID:           "draft-1",
		To:           []Recipient{{Name: "王磊", Email: "wanglei@example.com"}, {Name: "陈晨", Email: "chenchen@example.com"}},
		Cc:           []Recipient{},
		Body:         "王磊、陈晨，你们好：\n\nQ4 市场预算方案我已经更新，重点调整了内容投放和线下活动的比例。请在本周五前确认各渠道额度，并回复是否有补充项。\n\n附件是预算明细，发布会排期稍后同步。\n\n谢谢！",
		Subject:      "",
		SubjectStale: false,
		UpdatedAt:    time.Date(2026, 11, 30, 9, 40, 0, 0, time.UTC),
	}

	history := []HistoryEntry{
		{
			ID: "h-0001", Subject: "Q4 市场预算方案确认",
			To:          []Recipient{{Name: "王磊", Email: "wanglei@example.com"}, {Name: "陈晨", Email: "chenchen@example.com"}},
			BodyExcerpt: "Q4 市场预算方案更新，请确认各渠道额度。", Source: "已采用", Sources: []string{"body", "recipient"},
			AdoptedCount: 4, CreatedAt: time.Date(2026, 11, 28, 8, 20, 0, 0, time.UTC),
		},
		{
			ID: "h-0002", Subject: "Q4 市场预算方案确认｜本周五前反馈",
			To:          []Recipient{{Name: "王磊", Email: "wanglei@example.com"}, {Name: "陈晨", Email: "chenchen@example.com"}},
			BodyExcerpt: "预算比例调整完成，本周五前请反馈意见。", Source: "已采用", Sources: []string{"body", "history"},
			AdoptedCount: 2, CreatedAt: time.Date(2026, 11, 26, 10, 5, 0, 0, time.UTC),
		},
		{
			ID: "h-0003", Subject: "Q4 市场预算方案确认 - 李娜",
			To:          []Recipient{{Name: "李娜", Email: "lina@example.com"}},
			BodyExcerpt: "与李娜确认预算方案。", Source: "历史主题", Sources: []string{"history"},
			AdoptedCount: 1, CreatedAt: time.Date(2026, 11, 24, 15, 30, 0, 0, time.UTC),
		},
		{
			ID: "h-0004", Subject: "关于Q4预算调整与渠道分配的说明",
			To:          []Recipient{{Name: "王磊", Email: "wanglei@example.com"}, {Name: "陈晨", Email: "chenchen@example.com"}},
			BodyExcerpt: "说明 Q4 预算调整背景与渠道分配原则。", Source: "已采用", Sources: []string{"body"},
			AdoptedCount: 3, CreatedAt: time.Date(2026, 11, 21, 7, 45, 0, 0, time.UTC),
		},
		{
			ID: "h-0005", Subject: "【待确认】Q4 预算明细与活动排期",
			To:          []Recipient{{Name: "王磊", Email: "wanglei@example.com"}, {Name: "陈晨", Email: "chenchen@example.com"}},
			BodyExcerpt: "预算明细和活动排期待确认。", Source: "已采用", Sources: []string{"body", "history"},
			AdoptedCount: 2, CreatedAt: time.Date(2026, 11, 19, 11, 10, 0, 0, time.UTC),
		},
		{
			ID: "h-0006", Subject: "Q4 市场渠道额度确认",
			To:          []Recipient{{Name: "王磊", Email: "wanglei@example.com"}},
			BodyExcerpt: "各市场渠道额度请确认。", Source: "历史主题", Sources: []string{"body"},
			AdoptedCount: 1, CreatedAt: time.Date(2026, 11, 17, 9, 0, 0, 0, time.UTC),
		},
		{
			ID: "h-0007", Subject: "发布会排期同步（11月30日更新）",
			To:          []Recipient{{Name: "王磊", Email: "wanglei@example.com"}, {Name: "陈晨", Email: "chenchen@example.com"}},
			BodyExcerpt: "发布会排期已更新，请同步相关同学。", Source: "历史主题", Sources: []string{"body"},
			AdoptedCount: 1, CreatedAt: time.Date(2026, 11, 14, 16, 20, 0, 0, time.UTC),
		},
		{
			ID: "h-0008", Subject: "预算评审材料汇总",
			To:          []Recipient{{Name: "李娜", Email: "lina@example.com"}, {Name: "王磊", Email: "wanglei@example.com"}},
			BodyExcerpt: "预算评审材料汇总，请在评审前检查。", Source: "历史主题", Sources: []string{"body"},
			AdoptedCount: 2, CreatedAt: time.Date(2026, 11, 10, 6, 30, 0, 0, time.UTC),
		},
		{
			ID: "h-0009", Subject: "关于内容投放比例的建议",
			To:          []Recipient{{Name: "王磊", Email: "wanglei@example.com"}, {Name: "陈晨", Email: "chenchen@example.com"}},
			BodyExcerpt: "建议提高内容投放比例。", Source: "已采用", Sources: []string{"body"},
			AdoptedCount: 3, CreatedAt: time.Date(2026, 11, 6, 13, 15, 0, 0, time.UTC),
		},
		{
			ID: "h-0010", Subject: "市场周会：预算与排期",
			To: []Recipient{
				{Name: "王磊", Email: "wanglei@example.com"},
				{Name: "陈晨", Email: "chenchen@example.com"},
				{Name: "李娜", Email: "lina@example.com"},
			},
			BodyExcerpt: "市场周会议程：预算与排期。", Source: "历史主题", Sources: []string{"body"},
			AdoptedCount: 5, CreatedAt: time.Date(2026, 10, 30, 8, 0, 0, 0, time.UTC),
		},
	}
	return Data{Version: 1, Draft: draft, History: history}
}

// Package seed 提供首次启动时的示例线索，覆盖重复、漂移与冻结场景。
package seed

import (
	"time"

	"leadscore/internal/domain"
)

type SeedLead struct {
	Company     string
	ContactName string
	Email       string
	Phone       string
	Attributes  domain.Attributes
	Sources     []domain.Source
}

func src(names ...string) []domain.Source {
	now := time.Now().UTC()
	out := make([]domain.Source, 0, len(names))
	for _, n := range names {
		out = append(out, domain.Source{Name: n, FirstSeen: now})
	}
	return out
}

// Leads 返回示例线索。
func Leads() []SeedLead {
	return []SeedLead{
		{
			Company: "Acme Technology Inc.", ContactName: "张伟",
			Email: "zhang.wei@acme.com", Phone: "+86 138-0013-8000",
			Attributes: domain.Attributes{
				Industry: "科技/软件", CompanySize: 500, WebsiteVisits: 18,
				EmailOpens: 7, DemoRequested: true, WhitepaperDownload: true,
				LastActivityDays: 2, ContactTitle: "总监",
			},
			Sources: src("官网表单", "展会扫码"),
		},
		{
			Company: "Acme Technologies Ltd", ContactName: "张伟",
			Email: "zhang.wei@acme.com", Phone: "13800138000",
			Attributes: domain.Attributes{
				Industry: "科技/软件", CompanySize: 300, WebsiteVisits: 6,
				EmailOpens: 2, LastActivityDays: 9, ContactTitle: "经理",
			},
			Sources: src("电话外呼"),
		},
		{
			Company: "恒信金融", ContactName: "李娜",
			Email: "lina@hengxin.cn", Phone: "021-5588-6699",
			Attributes: domain.Attributes{
				Industry: "金融", CompanySize: 1200, WebsiteVisits: 22,
				EmailOpens: 12, DemoRequested: true, WhitepaperDownload: true,
				LastActivityDays: 1, ContactTitle: "高管(CEO/VP)",
			},
			Sources: src("白皮书下载", "销售引荐"),
		},
		{
			Company: "恒信金融集团", ContactName: "李娜",
			Email: "li.na@hengxin.cn", Phone: "02155886699",
			Attributes: domain.Attributes{
				Industry: "金融", CompanySize: 1200, WebsiteVisits: 3,
				EmailOpens: 1, LastActivityDays: 20,
			},
			Sources: src("市场活动"),
		},
		{
			Company: "蓝海零售", ContactName: "王强",
			Email: "wangq@bluesea.com", Phone: "13912345678",
			Attributes: domain.Attributes{
				Industry: "零售", CompanySize: 60, WebsiteVisits: 8,
				EmailOpens: 4, WhitepaperDownload: true,
				LastActivityDays: 6, ContactTitle: "经理",
			},
			Sources: src("官网表单"),
		},
		{
			Company: "绿洲咖啡连锁", ContactName: "陈静",
			Email: "chenjing@oasis.cn", Phone: "13700001111",
			Attributes: domain.Attributes{
				Industry: "零售", CompanySize: 25, WebsiteVisits: 1,
				EmailOpens: 0, LastActivityDays: 45,
			},
			Sources: src("名录采购"),
		},
		{
			Company: "明德医疗", ContactName: "刘洋",
			Email: "liuyang@mingde-med.com", Phone: "010-8899-0011",
			Attributes: domain.Attributes{
				Industry: "医疗健康", CompanySize: 200, WebsiteVisits: 12,
				EmailOpens: 6, DemoRequested: true, LastActivityDays: 4,
				ContactTitle: "总监",
			},
			Sources: src("行业峰会"),
		},
		{
			Company: "明德医疗器械", ContactName: "刘阳",
			Email: "liuyang@mingde-med.com", Phone: "01088990011",
			Attributes: domain.Attributes{
				Industry: "医疗健康", CompanySize: 200, WebsiteVisits: 2,
				EmailOpens: 1, LastActivityDays: 12,
			},
			Sources: src("冷邮件"),
		},
	}
}

// Package model 提供本地 mock 评分模型：基于规则的加权打分，
// 不依赖任何外部服务或第三方库。
package model

import (
	"fmt"

	"leadscore/internal/domain"
)

// Score 计算线索得分并返回各因子明细，便于解释漂移原因。
func Score(a domain.Attributes) (int, []domain.FactorPoint) {
	factors := make([]domain.FactorPoint, 0, 8)

	industryPoints := map[string]int{
		"科技/软件": 12, "金融": 8, "医疗健康": 8,
		"制造业": 5, "零售": 5,
	}
	p := industryPoints[a.Industry]
	if p == 0 && a.Industry != "" {
		p = 2
	}
	factors = append(factors, domain.FactorPoint{
		Key: "industry", Label: "所属行业", Points: p,
		Detail: fmt.Sprintf("行业=%s", fallback(a.Industry, "未知")),
	})

	switch {
	case a.CompanySize >= 1000:
		p = 15
	case a.CompanySize >= 200:
		p = 12
	case a.CompanySize >= 50:
		p = 8
	case a.CompanySize >= 10:
		p = 5
	case a.CompanySize > 0:
		p = 2
	default:
		p = 0
	}
	factors = append(factors, domain.FactorPoint{
		Key: "companySize", Label: "公司规模", Points: p,
		Detail: fmt.Sprintf("员工数=%d", a.CompanySize),
	})

	switch {
	case a.WebsiteVisits >= 20:
		p = 12
	case a.WebsiteVisits >= 10:
		p = 9
	case a.WebsiteVisits >= 5:
		p = 6
	case a.WebsiteVisits >= 1:
		p = 3
	default:
		p = 0
	}
	factors = append(factors, domain.FactorPoint{
		Key: "websiteVisits", Label: "网站访问", Points: p,
		Detail: fmt.Sprintf("访问次数=%d", a.WebsiteVisits),
	})

	switch {
	case a.EmailOpens >= 10:
		p = 10
	case a.EmailOpens >= 5:
		p = 8
	case a.EmailOpens >= 1:
		p = 4
	default:
		p = 0
	}
	factors = append(factors, domain.FactorPoint{
		Key: "emailOpens", Label: "邮件打开", Points: p,
		Detail: fmt.Sprintf("打开次数=%d", a.EmailOpens),
	})

	if a.DemoRequested {
		p = 15
	} else {
		p = 0
	}
	factors = append(factors, domain.FactorPoint{
		Key: "demoRequested", Label: "演示申请", Points: p,
		Detail: boolText(a.DemoRequested),
	})

	if a.WhitepaperDownload {
		p = 5
	} else {
		p = 0
	}
	factors = append(factors, domain.FactorPoint{
		Key: "whitepaper", Label: "白皮书下载", Points: p,
		Detail: boolText(a.WhitepaperDownload),
	})

	switch {
	case a.LastActivityDays <= 3:
		p = 12
	case a.LastActivityDays <= 7:
		p = 9
	case a.LastActivityDays <= 14:
		p = 6
	case a.LastActivityDays <= 30:
		p = 3
	default:
		p = 0
	}
	factors = append(factors, domain.FactorPoint{
		Key: "lastActivity", Label: "最近活跃", Points: p,
		Detail: fmt.Sprintf("%d 天前有活动", a.LastActivityDays),
	})

	titlePoints := map[string]int{
		"高管(CEO/VP)": 8, "总监": 8, "经理": 5,
	}
	factors = append(factors, domain.FactorPoint{
		Key: "contactTitle", Label: "联系人职级", Points: titlePoints[a.ContactTitle],
		Detail: fmt.Sprintf("职级=%s", fallback(a.ContactTitle, "未知")),
	})

	total := 0
	for _, f := range factors {
		total += f.Points
	}
	if total > 100 {
		total = 100
	}
	if total < 0 {
		total = 0
	}
	return total, factors
}

func fallback(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

func boolText(b bool) string {
	if b {
		return "是"
	}
	return "否"
}

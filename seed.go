package main

import (
	"log"
	"time"
)

// seed 写入示例规范与文章，便于开箱体验。
func seed(s *Store) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.RuleSets = []RuleSet{
		{
			ID: "rs-wechat", Name: "微信公众号规范", Version: 1,
			Channels: []string{"wechat"}, Audiences: []string{"consumer"},
			ArticleTypes: []string{"promo", "news"},
			Rules: []Rule{
				{ID: "r-brand-case", Name: "品牌名大小写", Pattern: `brandgo`, Message: "品牌名应写作 BrandGo", Suggestion: "将 brandgo 替换为 BrandGo", Severity: "error", Enabled: true},
				{ID: "r-no-superlative", Name: "禁用极限词", Pattern: `最[好佳牛]|第一|顶级`, Message: "广告法限制极限词", Suggestion: "改为客观描述，如“广受好评”", Severity: "error", Enabled: true},
				{ID: "r-tone-friendly", Name: "亲切语气", Pattern: `用户`, Message: "面向消费者时建议用“你”代替“用户”", Suggestion: "用第二人称拉近距离", Severity: "info", Enabled: true},
			},
			UpdatedAt: time.Now(),
		},
		{
			ID: "rs-whitepaper", Name: "技术白皮书规范", Version: 1,
			Channels: []string{"website"}, Audiences: []string{"developer"},
			ArticleTypes: []string{"whitepaper"},
			Rules: []Rule{
				{ID: "r-brand-case", Name: "品牌名大小写", Pattern: `brandgo`, Message: "品牌名应写作 BrandGo", Suggestion: "将 brandgo 替换为 BrandGo", Severity: "error", Enabled: true},
				{ID: "r-no-casual", Name: "避免口语化", Pattern: `超好用|巨划算|yyds`, Message: "白皮书应保持专业语气", Suggestion: "改为正式书面表达", Severity: "warn", Enabled: true},
				{ID: "r-term-user", Name: "术语统一", Pattern: `你|你们`, Message: "技术文档中统一使用“用户/开发者”", Suggestion: "用“用户”或“开发者”替代第二人称", Severity: "info", Enabled: true},
			},
			UpdatedAt: time.Now(),
		},
	}
	s.Articles = []Article{
		{
			ID: "art-demo", Title: "春季新品发布", Channel: "wechat",
			Audience: "consumer", ArticleType: "promo", Status: "draft",
			Body:      "brandgo 春季新品上线，这是市面上最好的选择！用户现在下单可享优惠。",
			CreatedAt: time.Now(),
		},
	}
	if err := s.save(); err != nil {
		log.Printf("seed save: %v", err)
	}
}

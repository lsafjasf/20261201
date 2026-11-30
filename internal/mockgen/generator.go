package mockgen

import (
	"strings"
	"time"

	"socialcopy/internal/domain"
)

type profile struct {
	channel string
	angle   domain.Angle
	render  func(factMap) string
}

type factMap map[string]string

var profiles = []profile{
	{
		channel: "xiaohongshu",
		angle: domain.Angle{
			ID:      "scene",
			Label:   "通勤场景",
			Hook:    "从早八与健身时的负重感切入",
			ClaimID: "portable",
			Claim:   "轻装出门",
		},
		render: func(f factMap) string {
			return "早八赶车、下班去健身，包已经够满了。" +
				f.product() + "把「" + f.feature() + "」做成随手带走的日常配置，" +
				f.audience() + "轻装出门，也能按自己的节奏补水。" +
				f.offer() + "，主页看看日常用法。"
		},
	},
	{
		channel: "weibo",
		angle: domain.Angle{
			ID:      "evidence",
			Label:   "参数核验",
			Hook:    "先列容量、重量与杯口结构",
			ClaimID: "spec",
			Claim:   "规格可核验",
		},
		render: func(f factMap) string {
			return "把参数说清楚：" + f.product() + "，" + f.feature() +
				"。先看容量、重量与杯口结构，再判断是否适合你的通勤路线。" +
				f.offer() + " 详情：" + f.url()
		},
	},
	{
		channel: "wechat",
		angle: domain.Angle{
			ID:      "objection",
			Label:   "顾虑回应",
			Hook:    "回应清洗与密封两个日常顾虑",
			ClaimID: "care",
			Claim:   "清洁与密封可确认",
		},
		render: func(f factMap) string {
			return "自带杯的顾虑通常有两个：杯口难清洗、放包里不放心。" +
				f.product() + "围绕「" + f.feature() +
				"」做结构取舍，并给出清洁与密封说明。" +
				f.audience() + "可以先看步骤，再判断它是否适合每天使用。" +
				f.offer() + "。详情与尺寸：" + f.url()
		},
	},
}

func GenerateAll(facts []domain.Fact, ruleVersion domain.RuleVersion) []domain.Variant {
	values := toFactMap(facts)
	now := time.Now().UTC()
	result := make([]domain.Variant, 0, len(profiles))
	for _, item := range profiles {
		rule := ruleVersion.Channels[item.channel]
		result = append(result, domain.Variant{
			Channel:      item.channel,
			ChannelName:  rule.Name,
			Angle:        item.angle,
			Content:      strings.TrimSpace(item.render(values)),
			RulesVersion: ruleVersion.Version,
			GeneratedAt:  now,
			UpdatedAt:    now,
		})
	}
	return result
}

func toFactMap(facts []domain.Fact) factMap {
	values := factMap{}
	for _, fact := range facts {
		values[fact.Key] = strings.TrimSpace(fact.Value)
	}
	return values
}

func (f factMap) value(key, fallback string, limit int) string {
	value := f[key]
	if value == "" {
		value = fallback
	}
	runes := []rune(value)
	if len(runes) > limit {
		return string(runes[:limit]) + "…"
	}
	return value
}

func (f factMap) product() string {
	return f.value("product", "这款随行杯", 24)
}

func (f factMap) feature() string {
	return f.value("feature", "轻量杯身与日常容量", 30)
}

func (f factMap) audience() string {
	return f.value("audience", "通勤人群", 20)
}

func (f factMap) offer() string {
	return f.value("offer", "活动详情见主页", 28)
}

func (f factMap) url() string {
	return f.value("url", "https://example.com", 80)
}

func DefaultFacts() []domain.Fact {
	return []domain.Fact{
		{Key: "product", Label: "产品名称", Value: "AirSip 轻量随行杯"},
		{Key: "audience", Label: "目标人群", Value: "早八通勤与健身人群"},
		{Key: "feature", Label: "核心事实", Value: "360ml 容量，整杯约 210g"},
		{Key: "offer", Label: "活动信息", Value: "12 月 1–7 日下单赠杯刷"},
		{Key: "url", Label: "落地页", Value: "https://example.com/airsip"},
	}
}

func ChannelProfiles() []domain.Angle {
	result := make([]domain.Angle, 0, len(profiles))
	for _, item := range profiles {
		result = append(result, item.angle)
	}
	return result
}

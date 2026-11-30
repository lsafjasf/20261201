package classifier

import (
	"fmt"
	"strings"

	"churnlens/internal/domain"
)

func scoreByRules(user domain.User, version string) map[string]candidate {
	legacy := version == RuleV202610
	result := map[string]candidate{
		"price":      rulePrice(user, legacy),
		"feature":    ruleFeature(user, legacy),
		"service":    ruleService(user, legacy),
		"competitor": ruleCompetitor(user, legacy),
		"engagement": ruleEngagement(user, legacy),
	}
	if !legacy {
		boostCoOccurrence(result)
	}
	for code, value := range result {
		value.score = capScore(value.score)
		result[code] = value
	}
	return result
}

func rulePrice(user domain.User, legacy bool) candidate {
	value := candidate{code: "price"}
	increase := user.Signals.BillingIncreasePct
	switch {
	case increase >= 30:
		value.score += 44
		value.evidence = append(value.evidence, domain.Evidence{
			Source: "rule", Kind: "billing", Title: "续约报价显著上涨",
			Detail: fmt.Sprintf("续约金额较上一周期上涨 %d%%，超过价格敏感阈值 30%%。", increase),
			Weight: 44,
		})
	case increase >= 15:
		value.score += 28
		value.evidence = append(value.evidence, domain.Evidence{
			Source: "rule", Kind: "billing", Title: "续约成本上升",
			Detail: fmt.Sprintf("续约金额上涨 %d%%，可能影响续费决策。", increase),
			Weight: 28,
		})
	case increase > 0:
		value.score += 10
	}

	if keyword, ok := findKeyword(user.Signals.Feedback, "价格", "报价", "涨价", "太贵", "预算", "折扣", "成本"); ok {
		weight := 24
		if legacy {
			weight = 16
		}
		value.score += weight
		value.evidence = append(value.evidence, domain.Evidence{
			Source: "rule", Kind: "feedback", Title: "客户反馈中出现价格信号",
			Detail: fmt.Sprintf("流失访谈提到“%s”，原声：%s", keyword, clip(user.Signals.Feedback, 72)),
			Weight: weight,
		})
	}
	if user.Signals.NPS <= 5 && increase >= 15 {
		value.score += 8
	}
	value.summary = priceSummary(user, value.score)
	return value
}

func ruleFeature(user domain.User, legacy bool) candidate {
	value := candidate{code: "feature"}
	requests := user.Signals.FeatureRequests
	if len(requests) > 0 {
		limit := min(len(requests), 3)
		for _, request := range requests[:limit] {
			weight := 13
			if legacy {
				weight = 10
			}
			value.score += weight
			value.evidence = append(value.evidence, domain.Evidence{
				Source: "rule", Kind: "feature_request", Title: "关键功能需求未满足",
				Detail: request, Weight: weight,
			})
		}
	}
	if keyword, ok := findKeyword(user.Signals.Feedback, "功能", "api", "集成", "导出", "审批", "自动化", "报表", "工作流"); ok {
		weight := 20
		if legacy {
			weight = 14
		}
		value.score += weight
		value.evidence = append(value.evidence, domain.Evidence{
			Source: "rule", Kind: "feedback", Title: "反馈指向产品能力缺口",
			Detail: fmt.Sprintf("命中“%s”信号，原声：%s", keyword, clip(user.Signals.Feedback, 72)),
			Weight: weight,
		})
	}
	if len(requests) >= 2 && user.Signals.UsageDropPct >= 35 {
		value.score += 14
		value.evidence = append(value.evidence, domain.Evidence{
			Source: "rule", Kind: "usage", Title: "需求积压伴随使用下降",
			Detail: fmt.Sprintf("累计 %d 项功能需求未满足，同期使用量下降 %d%%。", len(requests), user.Signals.UsageDropPct),
			Weight: 14,
		})
	}
	value.summary = featureSummary(user, value.score)
	return value
}

func ruleService(user domain.User, legacy bool) candidate {
	value := candidate{code: "service"}
	tickets := user.Signals.SupportTickets
	if tickets >= 2 {
		weight := tickets * 6
		if legacy {
			weight = tickets * 5
		}
		value.score += weight
		value.evidence = append(value.evidence, domain.Evidence{
			Source: "rule", Kind: "ticket", Title: "求助频率偏高",
			Detail: fmt.Sprintf("流失前共产生 %d 张支持工单。", tickets), Weight: weight,
		})
	}
	if unresolved := user.Signals.UnresolvedTickets; unresolved > 0 {
		weight := unresolved * 15
		value.score += weight
		value.evidence = append(value.evidence, domain.Evidence{
			Source: "rule", Kind: "ticket", Title: "未闭环工单形成体验风险",
			Detail: fmt.Sprintf("流失前仍有 %d 张工单未闭环。", unresolved), Weight: weight,
		})
	}
	if keyword, ok := findKeyword(user.Signals.Feedback, "响应", "工单", "客服", "支持", "交付", "培训"); ok {
		weight := 22
		if legacy {
			weight = 16
		}
		value.score += weight
		value.evidence = append(value.evidence, domain.Evidence{
			Source: "rule", Kind: "feedback", Title: "反馈切入服务体验",
			Detail: fmt.Sprintf("命中“%s”信号，原声：%s", keyword, clip(user.Signals.Feedback, 72)),
			Weight: weight,
		})
	}
	value.summary = serviceSummary(user)
	return value
}

func ruleCompetitor(user domain.User, legacy bool) candidate {
	value := candidate{code: "competitor"}
	mentions := user.Signals.CompetitorMentions
	if mentions > 0 {
		weight := min(mentions, 3) * 20
		if legacy {
			weight = min(mentions, 3) * 16
		}
		value.score += weight
		value.evidence = append(value.evidence, domain.Evidence{
			Source: "rule", Kind: "competitor", Title: "出现竞品对比",
			Detail: fmt.Sprintf("流失沟通中 %d 次提及竞品或替代方案。", mentions), Weight: weight,
		})
	}
	if keyword, ok := findKeyword(user.Signals.Feedback, "竞品", "替换", "切换", "迁移", "对标"); ok {
		value.score += 22
		value.evidence = append(value.evidence, domain.Evidence{
			Source: "rule", Kind: "feedback", Title: "明确表达替代意图",
			Detail: fmt.Sprintf("命中“%s”信号，原声：%s", keyword, clip(user.Signals.Feedback, 72)),
			Weight: 22,
		})
	}
	value.summary = "竞品替换信号明确，需结合价格与功能差距复核。"
	return value
}

func ruleEngagement(user domain.User, legacy bool) candidate {
	value := candidate{code: "engagement"}
	drop := user.Signals.UsageDropPct
	if drop >= 45 {
		weight := drop / 2
		if legacy {
			weight = weight * 4 / 5
		}
		value.score += weight
		value.evidence = append(value.evidence, domain.Evidence{
			Source: "rule", Kind: "usage", Title: "核心使用量快速下滑",
			Detail: fmt.Sprintf("流失前使用量下降 %d%%，价值实现出现明显断点。", drop), Weight: weight,
		})
	}
	if user.Signals.LastActiveDays >= 14 {
		weight := min(12+user.Signals.LastActiveDays, 28)
		value.score += weight
		value.evidence = append(value.evidence, domain.Evidence{
			Source: "rule", Kind: "activity", Title: "活跃间隔持续拉长",
			Detail: fmt.Sprintf("流失前最后一次有效使用距续约节点 %d 天。", user.Signals.LastActiveDays), Weight: weight,
		})
	}
	if user.Signals.NPS <= 5 {
		weight := 12
		value.score += weight
		value.evidence = append(value.evidence, domain.Evidence{
			Source: "rule", Kind: "survey", Title: "价值感知偏低",
			Detail: fmt.Sprintf("最近 NPS 为 %d，低于健康阈值 6。", user.Signals.NPS), Weight: weight,
		})
	}
	value.summary = "活跃与价值感知同步走弱，需确认是否为主因或结果性指标。"
	return value
}

func boostCoOccurrence(result map[string]candidate) {
	price, feature := result["price"], result["feature"]
	if price.score >= 20 && len(feature.evidence) > 0 {
		price.score += 7
		price.evidence = append(price.evidence, domain.Evidence{
			Source: "rule", Kind: "cross_signal", Title: "价格与功能缺口同时出现",
			Detail: "续费成本上升与功能需求积压共同出现，判定为复合流失风险。", Weight: 7,
		})
	}
	price.summary = priceSummaryForCandidate(price)
	result["price"] = price

	feature = result["feature"]
	if feature.score >= 20 && price.score >= 20 {
		feature.score += 5
		feature.evidence = append(feature.evidence, domain.Evidence{
			Source: "rule", Kind: "cross_signal", Title: "产品能力与预算约束叠加",
			Detail: "功能缺口叠加续费成本，使采购决策更难通过。", Weight: 5,
		})
	}
	result["feature"] = feature
}

func findKeyword(text string, keywords ...string) (string, bool) {
	lower := strings.ToLower(text)
	for _, keyword := range keywords {
		if strings.Contains(lower, strings.ToLower(keyword)) {
			return keyword, true
		}
	}
	return "", false
}

func clip(text string, limit int) string {
	runes := []rune(strings.TrimSpace(text))
	if len(runes) <= limit {
		return string(runes)
	}
	return string(runes[:limit]) + "…"
}

func priceSummary(user domain.User, score int) string {
	return priceSummaryForCandidate(candidate{score: score, code: "price"})
}

func priceSummaryForCandidate(value candidate) string {
	if len(value.evidence) >= 2 {
		return "续费涨幅与价格敏感反馈相互印证，价格是主要决策阻力。"
	}
	return "价格相关信号达到归因阈值，建议复核报价与客户预算变化。"
}

func featureSummary(user domain.User, score int) string {
	if len(user.Signals.FeatureRequests) >= 2 {
		return "多项关键能力缺口未满足，并伴随使用下降，形成产品侧流失拉力。"
	}
	return "功能需求与使用行为共同指向产品能力缺口。"
}

func serviceSummary(user domain.User) string {
	if user.Signals.UnresolvedTickets > 0 {
		return "未闭环工单与服务反馈叠加，体验问题已影响续费信心。"
	}
	return "服务交互信号集中，建议核查响应时效与问题闭环质量。"
}

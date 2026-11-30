package classifier

import (
	"fmt"

	"churnlens/internal/domain"
)

// scoreByMockModel is a deterministic local stand-in for a hosted model.
// It only reads the user's stored signals and never performs network I/O.
func scoreByMockModel(user domain.User, version string) map[string]candidate {
	calibration := 0
	if version == ModelV3 {
		calibration = 7
	}
	result := map[string]candidate{
		"price":      modelPrice(user, calibration),
		"feature":    modelFeature(user, calibration),
		"service":    modelService(user, calibration),
		"competitor": modelCompetitor(user, calibration),
		"engagement": modelEngagement(user, calibration),
	}
	if version == ModelV3 {
		boostModelCoOccurrence(result)
	}
	for code, value := range result {
		value.score = capScore(value.score)
		result[code] = value
	}
	return result
}

func modelPrice(user domain.User, calibration int) candidate {
	value := candidate{code: "price"}
	increase := user.Signals.BillingIncreasePct
	if increase > 0 {
		score := increase
		value.score += score
		value.evidence = append(value.evidence, modelEvidence(
			"billing_anomaly",
			fmt.Sprintf("模型识别到续约金额变化 %+d%%", increase),
			fmt.Sprintf("金额变化是价格流失的基础特征，模型贡献 %d 分。", score),
			score,
		))
	}
	if _, ok := findKeyword(user.Signals.Feedback, "价格", "报价", "预算", "贵", "成本"); ok {
		value.score += 20
		value.evidence = append(value.evidence, modelEvidence(
			"text_intent", "文本意图：价格敏感",
			"本地 mock 模型从流失访谈中提取到价格敏感意图。", 20,
		))
	}
	value.score += calibration
	value.summary = "本地模型判断价格阻力较强，需结合客户预算与价值感知复核。"
	return value
}

func modelFeature(user domain.User, calibration int) candidate {
	value := candidate{code: "feature"}
	count := len(user.Signals.FeatureRequests)
	if count > 0 {
		score := min(count, 4) * 14
		value.score += score
		value.evidence = append(value.evidence, modelEvidence(
			"feature_gap",
			fmt.Sprintf("模型提取到 %d 项能力缺口", count),
			"功能请求聚类指向产品能力与客户工作流不匹配。", score,
		))
	}
	if _, ok := findKeyword(user.Signals.Feedback, "功能", "api", "集成", "导出", "审批", "自动化"); ok {
		value.score += 18
		value.evidence = append(value.evidence, modelEvidence(
			"text_intent", "文本意图：功能缺口",
			"访谈文本与功能请求形成一致的产品能力信号。", 18,
		))
	}
	if user.Signals.UsageDropPct >= 35 {
		value.score += user.Signals.UsageDropPct / 4
	}
	value.score += calibration
	value.summary = "模型将功能缺口与使用下降关联，判断产品能力影响留存。"
	return value
}

func modelService(user domain.User, calibration int) candidate {
	value := candidate{code: "service"}
	if user.Signals.SupportTickets > 0 {
		score := user.Signals.SupportTickets*4 + user.Signals.UnresolvedTickets*13
		value.score += score
		value.evidence = append(value.evidence, modelEvidence(
			"support_pattern",
			"支持交互模式偏离健康客户",
			fmt.Sprintf("工单 %d 张、未闭环 %d 张，模型贡献 %d 分。", user.Signals.SupportTickets, user.Signals.UnresolvedTickets, score),
			score,
		))
	}
	if _, ok := findKeyword(user.Signals.Feedback, "响应", "工单", "客服", "支持", "交付"); ok {
		value.score += 18
		value.evidence = append(value.evidence, modelEvidence(
			"text_intent", "文本意图：服务体验",
			"客户原声包含服务响应或问题闭环相关表达。", 18,
		))
	}
	value.score += calibration / 2
	value.summary = "服务交互与文本意图相互支持，存在体验侧流失风险。"
	return value
}

func modelCompetitor(user domain.User, calibration int) candidate {
	value := candidate{code: "competitor"}
	if user.Signals.CompetitorMentions > 0 {
		score := min(user.Signals.CompetitorMentions, 3) * 22
		value.score += score
		value.evidence = append(value.evidence, modelEvidence(
			"competitor_intent",
			"模型识别到替代方案讨论",
			fmt.Sprintf("流失沟通中共出现 %d 次竞品信号。", user.Signals.CompetitorMentions),
			score,
		))
	}
	if _, ok := findKeyword(user.Signals.Feedback, "竞品", "替换", "切换", "迁移"); ok {
		value.score += 20
		value.evidence = append(value.evidence, modelEvidence(
			"text_intent", "文本意图：替代/迁移",
			"本地 mock 模型在访谈文本中识别到迁移意图。", 20,
		))
	}
	value.score += calibration / 2
	value.summary = "替代意图可作为独立原因，也可能放大价格与功能不满。"
	return value
}

func modelEngagement(user domain.User, calibration int) candidate {
	value := candidate{code: "engagement"}
	if user.Signals.UsageDropPct > 0 {
		score := user.Signals.UsageDropPct / 2
		value.score += score
		value.evidence = append(value.evidence, modelEvidence(
			"usage_decline", "使用轨迹持续走弱",
			fmt.Sprintf("流失前使用量下降 %d%%，模型贡献 %d 分。", user.Signals.UsageDropPct, score),
			score,
		))
	}
	if user.Signals.LastActiveDays >= 14 {
		score := min(user.Signals.LastActiveDays, 35)
		value.score += score
		value.evidence = append(value.evidence, modelEvidence(
			"activity_gap", "活跃间隔拉长",
			fmt.Sprintf("最后有效使用距流失节点 %d 天。", user.Signals.LastActiveDays),
			score,
		))
	}
	if user.Signals.NPS <= 5 {
		value.score += 10
	}
	value.score += calibration / 2
	value.summary = "使用频率与价值感知下降，需判断是独立原因还是其他原因的结果。"
	return value
}

func boostModelCoOccurrence(result map[string]candidate) {
	price, feature := result["price"], result["feature"]
	if price.score >= 18 && feature.score >= 18 {
		price.score += 8
		price.evidence = append(price.evidence, modelEvidence(
			"co_occurrence", "复合信号：价格 × 功能",
			"模型检测到预算压力与产品能力缺口同时出现，提升价格原因的置信度。", 8,
		))
		result["price"] = price

		feature.score += 8
		feature.evidence = append(feature.evidence, modelEvidence(
			"co_occurrence", "复合信号：功能 × 价格",
			"功能缺口与预算约束共同出现，支持将产品能力保留为次因。", 8,
		))
		result["feature"] = feature
	}
}

func modelEvidence(kind, title, detail string, weight int) domain.Evidence {
	return domain.Evidence{
		Source: "model", Kind: kind, Title: title, Detail: detail, Weight: weight,
	}
}

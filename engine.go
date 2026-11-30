package main

import (
	"fmt"
	"math"
	"time"
)

func buildEvidenceCompleteness(order Order, policy Policy) EvidenceCompleteness {
	result := EvidenceCompleteness{
		RequiredCount: len(policy.RequiredEvidence),
		Missing:       []string{},
	}

	for _, requirement := range policy.RequiredEvidence {
		hasValidEvidence := false
		for _, evidence := range order.Evidence {
			if evidence.Kind == requirement.Kind && evidence.State == EvidenceValid {
				hasValidEvidence = true
				break
			}
		}
		if hasValidEvidence {
			result.ValidCount++
		} else {
			result.Missing = append(result.Missing, requirement.Label)
		}
	}

	for _, evidence := range order.Evidence {
		if evidence.State == EvidenceConflicting {
			result.ConflictingCount++
		}
	}

	if result.RequiredCount > 0 {
		result.Percent = int(math.Round(float64(result.ValidCount) * 100 / float64(result.RequiredCount)))
	}
	result.Complete = result.RequiredCount > 0 && len(result.Missing) == 0
	return result
}

func evaluateRules(order Order, policy Policy, completeness EvidenceCompleteness, now time.Time) RuleEvaluation {
	evaluation := RuleEvaluation{
		Hits:        []RuleHit{},
		Checks:      []RuleCheck{},
		EvaluatedAt: now.UTC().Format(time.RFC3339),
	}

	statusAllowed := containsString(policy.AllowedStatuses, order.Status)
	statusDetail := fmt.Sprintf("订单状态为 %s，不在政策允许状态内", order.Status)
	if statusAllowed {
		statusDetail = fmt.Sprintf("订单状态为 %s，符合政策受理范围", order.Status)
	}
	evaluation.Checks = append(evaluation.Checks, RuleCheck{
		Code: "ORDER_STATUS", Title: "订单状态", Passed: statusAllowed, Detail: statusDetail,
	})
	if !statusAllowed {
		evaluation.Hits = append(evaluation.Hits, RuleHit{
			Code: "ORDER_STATUS", Title: "订单状态不可受理", Severity: "block", Detail: statusDetail,
		})
	}

	referenceText := order.DeliveredAt
	if referenceText == "" {
		referenceText = order.PurchasedAt
	}
	referenceTime, parseErr := time.Parse(time.RFC3339, referenceText)
	windowPassed := false
	windowDetail := "订单缺少可用的时间信息，无法校验退款时限"
	if parseErr == nil {
		windowPassed = now.Sub(referenceTime) <= time.Duration(policy.RefundWindowDays)*24*time.Hour
		windowDetail = fmt.Sprintf(
			"签收于 %s，政策版本 %s 的退款窗口为 %d 天",
			referenceTime.Format("2006-01-02 15:04"),
			policy.Version,
			policy.RefundWindowDays,
		)
		if !windowPassed {
			windowDetail += "，当前已超出退款窗口"
		}
	}
	evaluation.Checks = append(evaluation.Checks, RuleCheck{
		Code: "POLICY_WINDOW", Title: "政策时限", Passed: windowPassed, Detail: windowDetail,
	})
	if !windowPassed {
		evaluation.Hits = append(evaluation.Hits, RuleHit{
			Code: "POLICY_WINDOW", Title: "超出退款窗口", Severity: "block", Detail: windowDetail,
		})
	}

	var matchedException *PolicyException
	for index := range policy.Exceptions {
		if policy.Exceptions[index].Category == order.Category {
			matchedException = &policy.Exceptions[index]
			break
		}
	}
	exceptionPassed := matchedException == nil
	exceptionDetail := fmt.Sprintf("商品分类 %s 未命中政策例外", order.CategoryName)
	if matchedException != nil {
		exceptionDetail = matchedException.Title + "：" + matchedException.Detail
		evaluation.Hits = append(evaluation.Hits, RuleHit{
			Code: "POLICY_EXCEPTION", Title: matchedException.Title, Severity: "exception", Detail: exceptionDetail,
		})
	}
	evaluation.Checks = append(evaluation.Checks, RuleCheck{
		Code: "POLICY_EXCEPTION", Title: "政策例外", Passed: exceptionPassed, Detail: exceptionDetail,
	})

	evidencePassed := completeness.Complete
	evidenceDetail := fmt.Sprintf("必备材料 %d/%d 完整", completeness.ValidCount, completeness.RequiredCount)
	if !evidencePassed {
		evidenceDetail = "缺少：" + joinChinese(completeness.Missing)
		evaluation.Hits = append(evaluation.Hits, RuleHit{
			Code: "EVIDENCE_INCOMPLETE", Title: "证据材料不完整", Severity: "block", Detail: evidenceDetail,
		})
	}
	evaluation.Checks = append(evaluation.Checks, RuleCheck{
		Code: "EVIDENCE_COMPLETE", Title: "证据完整度", Passed: evidencePassed, Detail: evidenceDetail,
	})

	conflictPassed := completeness.ConflictingCount == 0
	conflictDetail := "未发现材料冲突"
	if !conflictPassed {
		conflictDetail = fmt.Sprintf("发现 %d 份冲突材料，需人工核验材料真实性", completeness.ConflictingCount)
		evaluation.Hits = append(evaluation.Hits, RuleHit{
			Code: "EVIDENCE_CONFLICT", Title: "材料存在冲突", Severity: "exception", Detail: conflictDetail,
		})
	}
	evaluation.Checks = append(evaluation.Checks, RuleCheck{
		Code: "EVIDENCE_CONFLICT", Title: "材料一致性", Passed: conflictPassed, Detail: conflictDetail,
	})

	evaluation.Passed = len(evaluation.Hits) == 0
	return evaluation
}

func runMockModel(order Order, policy Policy, completeness EvidenceCompleteness, rules RuleEvaluation, now time.Time) ModelSuggestion {
	suggestion := ModelSuggestion{
		Provider:    "local-mock",
		Model:       "refund-reviewer-v1",
		Suggestion:  "approve",
		Confidence:  0.87,
		Rationale:   []string{},
		GeneratedAt: now.UTC().Format(time.RFC3339),
	}

	rationales := []string{
		fmt.Sprintf("订单状态 %s 与政策 %s 已完成关联", order.Status, policy.Version),
		fmt.Sprintf("证据完整度 %d%%（%d/%d），冲突材料 %d 份", completeness.Percent, completeness.ValidCount, completeness.RequiredCount, completeness.ConflictingCount),
	}

	switch {
	case hasRuleHit(rules, "POLICY_WINDOW"):
		suggestion.Suggestion = "reject"
		suggestion.Confidence = 0.89
		rationales = append(rationales, "退款申请已超出订单绑定政策版本的退款窗口")
	case hasRuleHit(rules, "ORDER_STATUS"):
		suggestion.Suggestion = "reject"
		suggestion.Confidence = 0.86
		rationales = append(rationales, "订单当前状态不在可退款状态集合内")
	case hasRuleHit(rules, "POLICY_EXCEPTION"):
		suggestion.Suggestion = "manual"
		suggestion.Confidence = 0.64
		rationales = append(rationales, "命中政策例外，本地模型不作出最终结论")
	case hasRuleHit(rules, "EVIDENCE_CONFLICT"):
		suggestion.Suggestion = "manual"
		suggestion.Confidence = 0.58
		rationales = append(rationales, "材料金额或内容存在冲突，需要人工核验")
	case hasRuleHit(rules, "EVIDENCE_INCOMPLETE"):
		suggestion.Suggestion = "manual"
		suggestion.Confidence = 0.55
		rationales = append(rationales, "必备证据不完整，建议补充材料后复核")
	case order.AmountCents >= 100000:
		suggestion.Suggestion = "manual"
		suggestion.Confidence = 0.69
		rationales = append(rationales, "退款金额较高，建议人工确认")
	default:
		rationales = append(rationales, "规则与本地模型判断一致，可作为人工通过的建议")
	}
	rationales = append(rationales, "本地 mock 仅生成建议，不替代人工审批")
	suggestion.Rationale = rationales
	return suggestion
}

func newReview(order Order, policy Policy, version int, previousReviewID string, createdBy string, now time.Time) Review {
	completeness := buildEvidenceCompleteness(order, policy)
	rules := evaluateRules(order, policy, completeness, now)
	model := runMockModel(order, policy, completeness, rules, now)
	reasons := make([]string, 0, len(rules.Hits))
	for _, hit := range rules.Hits {
		reasons = append(reasons, hit.Title+"："+hit.Detail)
	}

	return Review{
		ID:                   newID("RV"),
		OrderID:              order.ID,
		Version:              version,
		PolicyVersion:        policy.Version,
		OrderStatus:          order.Status,
		EvidenceRevision:     order.EvidenceRevision,
		CreatedAt:            now.UTC().Format(time.RFC3339),
		CreatedBy:            createdBy,
		PreviousReviewID:     previousReviewID,
		Evidence:             append([]Evidence(nil), order.Evidence...),
		EvidenceCompleteness: completeness,
		Rules:                rules,
		Model:                model,
		ManualRequired:       len(rules.Hits) > 0,
		ManualReasons:        reasons,
		Status:               ReviewPending,
	}
}

func hasRuleHit(rules RuleEvaluation, code string) bool {
	for _, hit := range rules.Hits {
		if hit.Code == code {
			return true
		}
	}
	return false
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func joinChinese(values []string) string {
	if len(values) == 0 {
		return "无"
	}
	result := values[0]
	for _, value := range values[1:] {
		result += "、" + value
	}
	return result
}

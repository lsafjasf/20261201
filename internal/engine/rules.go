package engine

import (
	"fmt"
	"strings"
	"time"

	"followup/internal/models"
)

// buildCandidates 根据最近沟通、开放待办和日历空档为单个客户生成候选动作。
func (e *Engine) buildCandidates(now time.Time, customer models.Customer, d *models.StoreData) []models.Suggestion {
	comms := recentComms(d.Communications, customer.ID, now)
	open := openTasks(d.Tasks, customer.ID)

	if len(comms) == 0 {
		return []models.Suggestion{e.noTouchCandidate(now, customer, open, d)}
	}

	candidates := make([]models.Suggestion, 0, len(actionSpecs))
	matchedTypes := make(map[string]bool)
	for _, comm := range comms {
		for _, spec := range actionSpecs {
			if matchedTypes[spec.Type] || !strings.Contains(comm.Summary, spec.Keyword) {
				continue
			}
			matchedTypes[spec.Type] = true
			candidates = append(candidates, e.keywordCandidate(now, customer, spec, comm, open, d))
		}
	}

	// 最近有沟通但未触发任何动作规则时，生成通用跟进电话。
	if len(candidates) == 0 {
		spec := specByType("followup_call")
		candidates = append(candidates, e.keywordCandidate(now, customer, spec, comms[0], open, d))
	}
	return candidates
}

func (e *Engine) keywordCandidate(
	now time.Time,
	customer models.Customer,
	spec actionSpec,
	comm models.Communication,
	open []models.Task,
	d *models.StoreData,
) models.Suggestion {
	basisList := []models.Basis{{
		Type:   "communication",
		Detail: fmt.Sprintf("%s沟通：%s", comm.Channel, comm.Summary),
		RefID:  comm.ID,
		At:     comm.At.Format(time.RFC3339),
	}}
	sug := models.Suggestion{
		CustomerID: customer.ID,
		Type:       spec.Type,
		Title:      spec.Title + "：" + customer.Company,
		Reason:     fmt.Sprintf("最近 %d 天内的%s沟通提到了“%s”，建议%s。", recentDays, comm.Channel, spec.Keyword, spec.Title),
		Basis:      basisList,
		Status:     models.SuggestionPending,
	}
	e.applyConflicts(now, &sug, customer, spec, open, d)
	return sug
}

func (e *Engine) noTouchCandidate(now time.Time, customer models.Customer, open []models.Task, d *models.StoreData) models.Suggestion {
	spec := specByType("followup_call")
	sug := models.Suggestion{
		CustomerID: customer.ID,
		Type:       spec.Type,
		Title:      spec.Title + "：" + customer.Company,
		Reason:     fmt.Sprintf("最近 %d 天没有任何沟通记录，建议主动电话跟进确认客户意向。", recentDays),
		Basis: []models.Basis{{
			Type:   "rule",
			Detail: fmt.Sprintf("超过 %d 天无沟通记录", recentDays),
			At:     now.Format(time.RFC3339),
		}},
		Status: models.SuggestionPending,
	}
	e.applyConflicts(now, &sug, customer, spec, open, d)
	return sug
}

// applyConflicts 依次检查客户状态、重复待办、历史忽略和日历空档，
// 任一不满足都把候选标记为冲突并写明原因（仍保留给销售决策）。
func (e *Engine) applyConflicts(
	now time.Time,
	sug *models.Suggestion,
	customer models.Customer,
	spec actionSpec,
	open []models.Task,
	d *models.StoreData,
) {
	if customer.Status == models.StatusChurned {
		sug.Conflict = true
		sug.Conflicts = append(sug.Conflicts, "客户已流失（状态 churned），推进类动作不再适用，建议先做流失复盘")
	}
	if customer.Status == models.StatusConverted {
		sug.Conflict = true
		sug.Conflicts = append(sug.Conflicts, "客户已成交（状态 converted），销售推进动作已完成，应转为交付/复购跟进")
	}

	for _, task := range open {
		if task.Type == sug.Type {
			sug.Conflict = true
			sug.Conflicts = append(sug.Conflicts, fmt.Sprintf(
				"与开放待办 %s（%s，状态 %s）动作重复，避免重复创建",
				task.ID, task.Title, task.Status,
			))
		}
	}

	for _, old := range d.Suggestions {
		if old.CustomerID != customer.ID || old.Type != sug.Type ||
			old.Status != models.SuggestionDismissed {
			continue
		}
		sug.Conflict = true
		reason := "无"
		if old.DismissReason != "" {
			reason = old.DismissReason
		}
		sug.Conflicts = append(sug.Conflicts, fmt.Sprintf(
			"同类候选 %s 此前已被忽略（原因：%s），如仍要执行请确认条件已变化",
			old.ID, reason,
		))
	}

	slot := findFreeSlot(now, spec.Minutes, d.CalendarEvents, d.Tasks)
	if slot == nil {
		sug.Conflict = true
		sug.Conflicts = append(sug.Conflicts, fmt.Sprintf(
			"未来 %d 个工作日内找不到 %d 分钟的日历空档，无法安排时间", searchWorkdays, spec.Minutes,
		))
		return
	}
	sug.Basis = append(sug.Basis, models.Basis{
		Type:   "calendar",
		Detail: fmt.Sprintf("日历空档：%s（%d 分钟）", slot.Format("01-02 15:04"), spec.Minutes),
		At:     slot.Format(time.RFC3339),
	})
}

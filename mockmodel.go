package main

import (
	"fmt"
	"sort"
	"time"
)

// MockModel is a local, deterministic stand-in for an LLM. It renders
// template-based summary lines from CRM records and keeps the source
// reference on every item it emits.
type MockModel struct{}

func (MockModel) Summarize(acct Account, opps []Opportunity, contacts []ContactRecord, tasks []Task) Brief {
	items := make([]BriefItem, 0, len(opps)+len(contacts)+len(tasks))

	openAmount := 0
	openCount := 0
	for _, o := range opps {
		items = append(items, BriefItem{
			ID:         "bi-" + o.ID,
			SourceKind: SourceOpportunity,
			SourceID:   o.ID,
			Text:       fmt.Sprintf("商机「%s」处于%s阶段，金额 ¥%s，预计 %s 成交。", o.Name, o.Stage, formatAmount(o.Amount), o.CloseDate),
		})
		if o.Stage != "已赢单" && o.Stage != "已输单" {
			openAmount += o.Amount
			openCount++
		}
	}

	for _, c := range contacts {
		items = append(items, BriefItem{
			ID:         "bi-" + c.ID,
			SourceKind: SourceContact,
			SourceID:   c.ID,
			Text:       fmt.Sprintf("%s 通过%s与%s沟通：%s", c.At, c.Channel, c.With, c.Summary),
		})
	}

	openTasks := 0
	for _, t := range tasks {
		if t.Done {
			continue
		}
		openTasks++
		items = append(items, BriefItem{
			ID:         "bi-" + t.ID,
			SourceKind: SourceTask,
			SourceID:   t.ID,
			Text:       fmt.Sprintf("待办：%s（截止 %s）。", t.Title, t.Due),
		})
	}

	sort.SliceStable(items, func(i, j int) bool { return items[i].ID < items[j].ID })

	conclusion := fmt.Sprintf(
		"%s（%s，%s 级客户，负责人 %s）当前有 %d 个进行中商机，合计 ¥%s；近期联系 %d 次；未完成待办 %d 项，建议优先推进临近截止的任务以支撑成交节点。",
		acct.Name, acct.Industry, acct.Tier, acct.Owner,
		openCount, formatAmount(openAmount), len(contacts), openTasks,
	)

	return Brief{
		AccountID:   acct.ID,
		GeneratedAt: time.Now().Format(time.RFC3339),
		Conclusion:  conclusion,
		Items:       items,
	}
}

func formatAmount(v int) string {
	s := fmt.Sprintf("%d", v)
	out := make([]byte, 0, len(s)+len(s)/3)
	for i := 0; i < len(s); i++ {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, s[i])
	}
	return string(out)
}

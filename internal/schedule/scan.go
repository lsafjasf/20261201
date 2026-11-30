package schedule

import (
	"sort"

	"content-calendar/internal/model"
)

// Warning describes a task already violating its dependency constraints.
type Warning struct {
	TaskID       string   `json:"taskId"`
	Title        string   `json:"title"`
	CurrentDate  string   `json:"currentDate"`
	EarliestDate string   `json:"earliestDate"`
	Blocking     []string `json:"blocking"`
	Locked       bool     `json:"locked"`
	CrossWeek    bool     `json:"crossWeek"`
	Moved        bool     `json:"moved"`
	Reason       string   `json:"reason"`
}

// Scan evaluates the current schedule without any hypothetical move.
// It surfaces constraint violations and tasks whose current plan differs
// from their original plan (cross-week moves keep the original date).
func (e *Engine) Scan(tasks []*model.Task) []Warning {
	order, byID := topoOrder(tasks)
	warnings := []Warning{}
	for _, id := range order {
		t := byID[id]
		earliest := ""
		blocking := []string{}
		for _, dep := range t.Dependencies {
			if d, ok := byID[dep]; ok {
				blocking = append(blocking, dep)
				earliest = maxDate(earliest, d.EffectiveDate())
			}
		}
		sort.Strings(blocking)
		current := t.EffectiveDate()
		violation := earliest != "" && current < earliest
		moved := t.OriginalDate != "" && t.PlannedDate != t.OriginalDate
		if !violation && !moved {
			continue
		}
		w := Warning{
			TaskID:       t.ID,
			Title:        t.Title,
			CurrentDate:  current,
			EarliestDate: earliest,
			Blocking:     blocking,
			Locked:       t.IsLocked(),
			CrossWeek:    moved && crossWeek(t.OriginalDate, t.PlannedDate),
			Moved:        moved,
		}
		switch {
		case violation && t.IsLocked():
			w.Reason = "人工锁定日期早于前置环节完成日期，存在延期风险"
		case violation:
			w.Reason = "当前日期早于前置环节最早可执行日期"
		case w.CrossWeek:
			w.Reason = "任务已跨周移动，原始计划日期为 " + t.OriginalDate
		default:
			w.Reason = "任务已从原始计划 " + t.OriginalDate + " 调整"
		}
		warnings = append(warnings, w)
	}
	return warnings
}

// ExportDeps flattens the graph into exportable edges.
func (e *Engine) ExportDeps(tasks []*model.Task) []model.DependencyEdge {
	byID := map[string]*model.Task{}
	for _, t := range tasks {
		byID[t.ID] = t
	}
	edges := []model.DependencyEdge{}
	for _, t := range tasks {
		for _, dep := range t.Dependencies {
			from, ok := byID[dep]
			if !ok {
				continue
			}
			edges = append(edges, model.DependencyEdge{
				FromID:    from.ID,
				FromTitle: from.Title,
				FromType:  from.Type,
				FromDate:  from.EffectiveDate(),
				ToID:      t.ID,
				ToTitle:   t.Title,
				ToType:    t.Type,
				ToDate:    t.EffectiveDate(),
				ToLocked:  t.IsLocked(),
				Activity:  t.Activity,
			})
		}
	}
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].Activity != edges[j].Activity {
			return edges[i].Activity < edges[j].Activity
		}
		if edges[i].FromID != edges[j].FromID {
			return edges[i].FromID < edges[j].FromID
		}
		return edges[i].ToID < edges[j].ToID
	})
	return edges
}

package schedule

import (
	"fmt"
	"sort"
	"time"

	"content-calendar/internal/model"
)

// Engine computes delay propagation suggestions over the task graph.
// It never mutates tasks: callers decide which suggestions to apply.
type Engine struct{}

func New() *Engine { return &Engine{} }

func parseDate(s string) time.Time {
	t, err := time.Parse(model.DateLayout, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

func maxDate(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	if b > a { // ISO yyyy-mm-dd sorts lexicographically
		return b
	}
	return a
}

// crossWeek reports whether two dates fall in different ISO weeks.
func crossWeek(a, b string) bool {
	ta, tb := parseDate(a), parseDate(b)
	y1, w1 := ta.ISOWeek()
	y2, w2 := tb.ISOWeek()
	return y1 != y2 || w1 != w2
}

// topoOrder returns task IDs in dependency order (dependencies first).
func topoOrder(tasks []*model.Task) ([]string, map[string]*model.Task) {
	byID := map[string]*model.Task{}
	indeg := map[string]int{}
	dependents := map[string][]string{}
	for _, t := range tasks {
		byID[t.ID] = t
		indeg[t.ID] = 0
	}
	for _, t := range tasks {
		for _, dep := range t.Dependencies {
			if _, ok := byID[dep]; ok {
				indeg[t.ID]++
				dependents[dep] = append(dependents[dep], t.ID)
			}
		}
	}
	queue := []string{}
	for id, d := range indeg {
		if d == 0 {
			queue = append(queue, id)
		}
	}
	sort.Strings(queue)
	order := []string{}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		order = append(order, id)
		next := append([]string{}, dependents[id]...)
		sort.Strings(next)
		for _, n := range next {
			indeg[n]--
			if indeg[n] == 0 {
				queue = append(queue, n)
			}
		}
	}
	return order, byID
}

// reachable returns downstream IDs (excluding trigger) that depend,
// transitively, on trigger.
func reachable(trigger string, tasks []*model.Task) map[string]bool {
	dependents := map[string][]string{}
	for _, t := range tasks {
		for _, dep := range t.Dependencies {
			dependents[dep] = append(dependents[dep], t.ID)
		}
	}
	seen := map[string]bool{}
	queue := []string{trigger}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, n := range dependents[cur] {
			if !seen[n] {
				seen[n] = true
				queue = append(queue, n)
			}
		}
	}
	return seen
}

// Preview simulates moving trigger to newDate and propagates the delay.
// Locked tasks receive suggestions but are returned under Blocked and keep
// their pinned date; propagation continues through them using the lock.
func (e *Engine) Preview(tasks []*model.Task, triggerID, newDate string) (*model.RescheduleResult, error) {
	if _, err := time.Parse(model.DateLayout, newDate); err != nil {
		return nil, fmt.Errorf("invalid date %q: %w", newDate, err)
	}
	order, byID := topoOrder(tasks)
	trigger, ok := byID[triggerID]
	if !ok {
		return nil, fmt.Errorf("trigger task %s not found", triggerID)
	}

	// effective dates under the hypothetical move
	effective := map[string]string{}
	for _, t := range tasks {
		effective[t.ID] = t.EffectiveDate()
	}
	effective[triggerID] = newDate

	downstream := reachable(triggerID, tasks)
	result := &model.RescheduleResult{TriggerTaskID: triggerID, Changes: []model.SuggestedChange{}, Blocked: []model.SuggestedChange{}}

	for _, id := range order {
		if !downstream[id] {
			continue
		}
		t := byID[id]
		earliest := ""
		blocking := []string{}
		for _, dep := range t.Dependencies {
			if _, ok := byID[dep]; !ok {
				continue
			}
			blocking = append(blocking, dep)
			earliest = maxDate(earliest, effective[dep])
		}
		sort.Strings(blocking)
		current := t.EffectiveDate()
		if earliest == "" || current >= earliest {
			continue
		}
		sug := model.SuggestedChange{
			TaskID:        t.ID,
			Title:         t.Title,
			CurrentDate:   current,
			SuggestedDate: earliest,
			EarliestDate:  earliest,
			Blocking:      blocking,
			Locked:        t.IsLocked(),
			CrossWeek:     crossWeek(current, earliest),
			Conflict:      hasConflict(tasks, t, earliest),
			Reason:        buildReason(byID, t, earliest, trigger),
		}
		if t.IsLocked() {
			sug.Reason = "日期已人工锁定，系统仅给出建议不自动覆盖：" + sug.Reason
			result.Blocked = append(result.Blocked, sug)
			effective[t.ID] = current // lock holds
		} else {
			result.Changes = append(result.Changes, sug)
			effective[t.ID] = earliest // propagate the suggested shift onward
		}
	}
	return result, nil
}

func buildReason(byID map[string]*model.Task, t *model.Task, earliest string, trigger *model.Task) string {
	deps := []string{}
	for _, dep := range t.Dependencies {
		if d, ok := byID[dep]; ok {
			deps = append(deps, fmt.Sprintf("%s(%s→%s)", d.Title, d.PlannedDate, d.EffectiveDate()))
		}
	}
	return fmt.Sprintf("前置环节 %s 延后，%s 最早可执行日期为 %s", joinNames(deps), t.Title, earliest)
}

func joinNames(items []string) string {
	out := ""
	for i, s := range items {
		if i > 0 {
			out += "、"
		}
		out += s
	}
	return out
}

// hasConflict flags another task in the same activity already occupying date.
func hasConflict(tasks []*model.Task, self *model.Task, date string) bool {
	for _, other := range tasks {
		if other.ID == self.ID || other.Activity == "" || other.Activity != self.Activity {
			continue
		}
		if other.Status == model.StatusDone {
			continue
		}
		if other.EffectiveDate() == date {
			return true
		}
	}
	return false
}

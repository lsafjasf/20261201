package engine

import (
	"time"

	"followup/internal/models"
)

var (
	workStartHour   = 9
	workEndHour     = 18
	slotGranularity = 15 * time.Minute
	searchWorkdays  = 3
)

type busyInterval struct {
	start time.Time
	end   time.Time
}

// findFreeSlot 在从 now 起的若干个工作日内，寻找长度至少为 minutes 的空档。
func findFreeSlot(now time.Time, minutes int, events []models.CalendarEvent, tasks []models.Task) *time.Time {
	busy := buildBusy(now.Location(), events, tasks)
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	for i := 0; i < searchWorkdays; i++ {
		candidate := day.AddDate(0, 0, i)
		if candidate.Weekday() == time.Saturday || candidate.Weekday() == time.Sunday {
			continue
		}
		windowStart := candidate.Add(time.Duration(workStartHour) * time.Hour)
		if windowStart.Before(now) {
			windowStart = now.Truncate(slotGranularity)
			if windowStart.Before(now) {
				windowStart = windowStart.Add(slotGranularity)
			}
		}
		windowEnd := candidate.Add(time.Duration(workEndHour) * time.Hour)
		if slot := scanWindow(windowStart, windowEnd, minutes, busy); slot != nil {
			return slot
		}
	}
	return nil
}

func scanWindow(start, end time.Time, minutes int, busy []busyInterval) *time.Time {
	need := time.Duration(minutes) * time.Minute
	for cursor := start; cursor.Add(need).Compare(end) <= 0; cursor = cursor.Add(slotGranularity) {
		candidateEnd := cursor.Add(need)
		if !overlapsAny(cursor, candidateEnd, busy) {
			t := cursor
			return &t
		}
	}
	return nil
}

func overlapsAny(start, end time.Time, busy []busyInterval) bool {
	for _, b := range busy {
		if start.Before(b.end) && b.start.Before(end) {
			return true
		}
	}
	return false
}

func buildBusy(loc *time.Location, events []models.CalendarEvent, tasks []models.Task) []busyInterval {
	out := make([]busyInterval, 0, len(events)+len(tasks))
	for _, evt := range events {
		out = append(out, busyInterval{
			start: evt.Start.In(loc),
			end:   evt.End.In(loc),
		})
	}
	for _, task := range tasks {
		if task.ScheduledAt == nil {
			continue
		}
		if task.Status == models.TaskCanceled || task.Status == models.TaskDone {
			continue
		}
		start := task.ScheduledAt.In(loc)
		out = append(out, busyInterval{
			start: start,
			end:   start.Add(actionMinutes(task.Type)),
		})
	}
	return out
}

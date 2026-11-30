package main

import (
	"sort"
	"time"
)

const (
	workDayStartHour = 7  // working window starts at 07:00 local
	workDayEndHour   = 22 // working window ends at 22:00 local
	slotGridMinutes  = 30
)

// ModelTool is a local mock of an LLM/agent "slot proposal" tool. It
// enumerates candidate slots on a grid and annotates each with per-
// participant conflicts and preparation-time requirements.
type ModelTool struct {
	cal *CalendarTool
}

func NewModelTool(cal *CalendarTool) *ModelTool { return &ModelTool{cal: cal} }

// SuggestSlots returns candidate slots over the next `days` days for the
// given participants, meeting duration and preparation buffer.
func (m *ModelTool) SuggestSlots(participantIDs []string, durationMin, prepMin, days int) []SlotCandidate {
	if days <= 0 || days > 14 {
		days = 5
	}
	now := time.Now()
	grid := now.Truncate(time.Duration(slotGridMinutes) * time.Minute)
	if grid.Before(now) {
		grid = grid.Add(time.Duration(slotGridMinutes) * time.Minute)
	}
	grid = grid.Add(time.Hour) // never propose slots starting within the hour
	end := now.AddDate(0, 0, days)

	var out []SlotCandidate
	for start := grid; start.Add(time.Duration(durationMin) * time.Minute).Before(end); start = start.Add(time.Duration(slotGridMinutes) * time.Minute) {
		slot := m.EvaluateSlot(participantIDs, start, durationMin, prepMin)
		// Skip slots that are outside working hours for everyone-relevant
		// checks only if ALL participants are outside hours; keep partially
		// usable slots visible but annotated.
		out = append(out, slot)
	}
	// Available slots first, then by start time.
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Available != out[j].Available {
			return out[i].Available
		}
		return out[i].Start.Before(out[j].Start)
	})
	if len(out) > 60 {
		out = out[:60]
	}
	return out
}

// EvaluateSlot checks one concrete slot: per-participant working hours in
// their own timezone, plus busy conflicts over [prepStart, end).
func (m *ModelTool) EvaluateSlot(participantIDs []string, start time.Time, durationMin, prepMin int) SlotCandidate {
	slot := SlotCandidate{
		Start:     start.UTC(),
		End:       start.Add(time.Duration(durationMin) * time.Minute).UTC(),
		PrepStart: start.Add(-time.Duration(prepMin) * time.Minute).UTC(),
		PrepMin:   prepMin,
	}
	for _, pid := range participantIDs {
		p, ok := m.cal.participant(pid)
		if !ok {
			continue
		}
		if !withinWorkingHours(slot.Start, slot.End, p.TimeZone) {
			slot.OutsideHours = append(slot.OutsideHours, p.Name)
		}
		for _, ev := range m.cal.FreeBusy(p.CalendarID, slot.PrepStart, slot.End) {
			slot.Conflicts = append(slot.Conflicts, Conflict{
				ParticipantID:   p.ID,
				ParticipantName: p.Name,
				EventTitle:      ev.Title,
				Start:           ev.Start,
				End:             ev.End,
				DuringPrep:      ev.End.After(slot.PrepStart) && !ev.End.After(slot.Start) && !ev.Start.Before(slot.PrepStart),
				BookingID:       ev.BookingID,
			})
		}
	}
	slot.Available = len(slot.Conflicts) == 0 && len(slot.OutsideHours) == 0
	return slot
}

// withinWorkingHours reports whether [start, end) fits inside the local
// working window of the given timezone.
func withinWorkingHours(start, end time.Time, tz string) bool {
	loc, err := time.LoadLocation(tz)
	if err != nil {
		loc = time.UTC
	}
	s := start.In(loc)
	last := end.In(loc).Add(-time.Nanosecond) // end is exclusive
	if s.Year() != last.Year() || s.YearDay() != last.YearDay() {
		return false // crosses local midnight
	}
	if s.Weekday() == time.Saturday || s.Weekday() == time.Sunday {
		return false
	}
	dayStart := time.Date(s.Year(), s.Month(), s.Day(), workDayStartHour, 0, 0, 0, loc)
	dayEnd := time.Date(s.Year(), s.Month(), s.Day(), workDayEndHour, 0, 0, 0, loc)
	return !s.Before(dayStart) && !end.In(loc).After(dayEnd)
}

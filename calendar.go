package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"
)

// CalendarTool is a local mock of an external calendar service. It holds
// per-participant calendars with busy events and persists to a JSON file.
type CalendarTool struct {
	mu      sync.Mutex
	path    string
	people  []Participant
	calByID map[string]*Calendar
}

func NewCalendarTool(path string) (*CalendarTool, error) {
	t := &CalendarTool{path: path, calByID: map[string]*Calendar{}}
	if data, err := os.ReadFile(path); err == nil {
		var snap struct {
			People    []Participant `json:"people"`
			Calendars []*Calendar   `json:"calendars"`
		}
		if err := json.Unmarshal(data, &snap); err != nil {
			return nil, fmt.Errorf("parse %s: %w", path, err)
		}
		t.people = snap.People
		for _, c := range snap.Calendars {
			t.calByID[c.ID] = c
		}
		return t, nil
	}
	t.seed()
	return t, t.saveLocked()
}

// seed builds the mock directory and deterministic busy events for the next
// 7 days, so demos always have realistic conflicts near "now".
func (t *CalendarTool) seed() {
	t.people = []Participant{
		{ID: "p-zhangwei", Name: "张伟", CalendarID: "cal-zhangwei", TimeZone: "Asia/Shanghai"},
		{ID: "p-lina", Name: "李娜", CalendarID: "cal-lina", TimeZone: "Asia/Shanghai"},
		{ID: "p-wangqiang", Name: "王强", CalendarID: "cal-wangqiang", TimeZone: "Asia/Shanghai"},
		{ID: "p-john", Name: "John Smith", CalendarID: "cal-john", TimeZone: "America/New_York"},
		{ID: "p-emma", Name: "Emma Brown", CalendarID: "cal-emma", TimeZone: "Europe/London"},
	}
	titles := []string{"站会", "评审", "客户电话", "1:1", "培训", "发布窗口"}
	now := time.Now()
	for pi, p := range t.people {
		cal := &Calendar{ID: p.CalendarID, Owner: p.Name, TimeZone: p.TimeZone}
		loc, err := time.LoadLocation(p.TimeZone)
		if err != nil {
			loc = time.UTC
		}
		for day := 0; day < 7; day++ {
			// Deterministic pseudo-random: 2-3 events per day per person.
			n := 2 + (pi+day)%2
			for k := 0; k < n; k++ {
				hour := 8 + (pi*3+day*5+k*7)%11 // 8..18 local
				start := time.Date(now.Year(), now.Month(), now.Day()+day, hour, 0, 0, 0, loc)
				dur := time.Duration(30+((pi+day+k)%3)*30) * time.Minute
				cal.Events = append(cal.Events, BusyEvent{
					ID:    fmt.Sprintf("seed-%s-%d-%d", p.ID, day, k),
					Title: titles[(pi+day+k)%len(titles)],
					Start: start.UTC(),
					End:   start.Add(dur).UTC(),
				})
			}
		}
		t.calByID[cal.ID] = cal
	}
}

func (t *CalendarTool) saveLocked() error {
	snap := struct {
		People    []Participant `json:"people"`
		Calendars []*Calendar   `json:"calendars"`
	}{People: t.people}
	for _, c := range t.calByID {
		snap.Calendars = append(snap.Calendars, c)
	}
	data, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return err
	}
	tmp := t.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, t.path)
}

func (t *CalendarTool) Participants() []Participant {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]Participant, len(t.people))
	copy(out, t.people)
	return out
}

func (t *CalendarTool) participant(id string) (Participant, bool) {
	for _, p := range t.people {
		if p.ID == id {
			return p, true
		}
	}
	return Participant{}, false
}

// FreeBusy returns busy events of a calendar overlapping [start, end).
func (t *CalendarTool) FreeBusy(calendarID string, start, end time.Time) []BusyEvent {
	t.mu.Lock()
	defer t.mu.Unlock()
	cal, ok := t.calByID[calendarID]
	if !ok {
		return nil
	}
	var out []BusyEvent
	for _, e := range cal.Events {
		if e.Start.Before(end) && e.End.After(start) {
			out = append(out, e)
		}
	}
	return out
}

// AddBusy records a busy event on a calendar (used when a booking is made).
func (t *CalendarTool) AddBusy(calendarID string, e BusyEvent) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	cal, ok := t.calByID[calendarID]
	if !ok {
		return fmt.Errorf("calendar %s not found", calendarID)
	}
	cal.Events = append(cal.Events, e)
	return t.saveLocked()
}

// RemoveBusyForBooking deletes all busy events linked to a booking.
func (t *CalendarTool) RemoveBusyForBooking(bookingID string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, cal := range t.calByID {
		kept := cal.Events[:0]
		for _, e := range cal.Events {
			if e.BookingID != bookingID {
				kept = append(kept, e)
			}
		}
		cal.Events = kept
	}
	return t.saveLocked()
}

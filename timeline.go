package main

import (
	"errors"
	"fmt"
	"sort"
	"time"
)

// KnownChannels is the fixed set of source channels an event can be
// reported through. Channels missing from a merged event are rendered
// as empty by the UI.
var KnownChannels = []string{"email", "ticket", "call"}

var knownStages = []string{"onboarding", "active", "support", "renewal"}

// Event is a single customer interaction as stored on disk. Multiple
// sources may report the same underlying event; they are merged into
// one Event whose Channels set records every reporting channel.
type Event struct {
	ID          string    `json:"id"`
	DedupKey    string    `json:"dedupKey"`
	CustomerID  string    `json:"customerId"`
	Type        string    `json:"type"` // email | ticket | call
	Stage       string    `json:"stage"`
	Title       string    `json:"title"`
	Detail      string    `json:"detail"`
	EventTime   time.Time `json:"eventTime"`
	ArrivalTime time.Time `json:"arrivalTime"`
	Channels    []string  `json:"channels"`
	Status      string    `json:"status"` // pending | confirmed
}

// IngestRequest is the payload accepted from an upstream reporter.
type IngestRequest struct {
	DedupKey   string    `json:"dedupKey"`
	CustomerID string    `json:"customerId"`
	Type       string    `json:"type"`
	Stage      string    `json:"stage"`
	Title      string    `json:"title"`
	Detail     string    `json:"detail"`
	EventTime  time.Time `json:"eventTime"`
	Channel    string    `json:"channel"`
	Status     string    `json:"status"`
}

func (r *IngestRequest) validate() error {
	if r.DedupKey == "" || r.CustomerID == "" || r.Title == "" {
		return errors.New("dedupKey, customerId and title are required")
	}
	if r.EventTime.IsZero() {
		return errors.New("eventTime is required")
	}
	if !contains(KnownChannels, r.Type) {
		return fmt.Errorf("type must be one of %v", KnownChannels)
	}
	if !contains(KnownChannels, r.Channel) {
		return fmt.Errorf("channel must be one of %v", KnownChannels)
	}
	if !contains(knownStages, r.Stage) {
		return fmt.Errorf("stage must be one of %v", knownStages)
	}
	if r.Status == "" {
		r.Status = "pending"
	}
	if r.Status != "pending" && r.Status != "confirmed" {
		return errors.New("status must be pending or confirmed")
	}
	return nil
}

// MergeResult describes what an ingest call changed.
type MergeResult struct {
	Event     Event `json:"event"`
	Merged    bool  `json:"merged"`    // true when deduplicated into an existing event
	Reordered bool  `json:"reordered"` // true when eventTime fell before the latest known event
}

// Timeline is the merged, event-time-ordered view for one customer.
type Timeline struct {
	CustomerID string    `json:"customerId"`
	Events     []Event   `json:"events"`
	Range      TimeRange `json:"range"`
}

// TimeRange tracks the min/max event times; it grows as events arrive.
type TimeRange struct {
	Min *time.Time `json:"min"`
	Max *time.Time `json:"max"`
}

func contains(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

func sortedChannels(channels []string) []string {
	out := make([]string, len(channels))
	copy(out, channels)
	sort.Strings(out)
	return out
}

// ingest adds or merges an event. Dedup is keyed on
// (customerId, dedupKey): repeat reports merge their channel into the
// existing event instead of creating a duplicate.
func (s *Store) ingest(req IngestRequest) (MergeResult, error) {
	if err := req.validate(); err != nil {
		return MergeResult{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range s.events {
		ev := &s.events[i]
		if ev.CustomerID == req.CustomerID && ev.DedupKey == req.DedupKey {
			if !contains(ev.Channels, req.Channel) {
				ev.Channels = sortedChannels(append(ev.Channels, req.Channel))
			}
			if req.Status == "confirmed" {
				ev.Status = "confirmed"
			}
			if err := s.saveLocked(); err != nil {
				return MergeResult{}, err
			}
			return MergeResult{Event: *ev, Merged: true}, nil
		}
	}

	latest, hasAny := latestEventTime(s.events, req.CustomerID)
	ev := Event{
		ID:          fmt.Sprintf("evt-%d", s.nextID),
		DedupKey:    req.DedupKey,
		CustomerID:  req.CustomerID,
		Type:        req.Type,
		Stage:       req.Stage,
		Title:       req.Title,
		Detail:      req.Detail,
		EventTime:   req.EventTime,
		ArrivalTime: time.Now().UTC(),
		Channels:    []string{req.Channel},
		Status:      req.Status,
	}
	s.nextID++
	s.events = append(s.events, ev)
	if err := s.saveLocked(); err != nil {
		return MergeResult{}, err
	}
	return MergeResult{
		Event:     ev,
		Merged:    false,
		Reordered: hasAny && ev.EventTime.Before(latest),
	}, nil
}

func latestEventTime(events []Event, customerID string) (time.Time, bool) {
	var latest time.Time
	found := false
	for _, ev := range events {
		if ev.CustomerID != customerID {
			continue
		}
		if !found || ev.EventTime.After(latest) {
			latest = ev.EventTime
			found = true
		}
	}
	return latest, found
}

// timeline returns the customer's merged events ordered by event time
// (arrival order is irrelevant), plus the current filter range.
func (s *Store) timeline(customerID string) Timeline {
	s.mu.Lock()
	defer s.mu.Unlock()

	tl := Timeline{CustomerID: customerID, Events: []Event{}}
	for _, ev := range s.events {
		if ev.CustomerID != customerID {
			continue
		}
		tl.Events = append(tl.Events, ev)
	}
	sort.SliceStable(tl.Events, func(i, j int) bool {
		if tl.Events[i].EventTime.Equal(tl.Events[j].EventTime) {
			return tl.Events[i].ID < tl.Events[j].ID
		}
		return tl.Events[i].EventTime.Before(tl.Events[j].EventTime)
	})
	if len(tl.Events) > 0 {
		minT := tl.Events[0].EventTime
		maxT := tl.Events[len(tl.Events)-1].EventTime
		tl.Range = TimeRange{Min: &minT, Max: &maxT}
	}
	return tl
}

// confirm marks an event confirmed so stage summaries may cite it.
func (s *Store) confirm(id string) (Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.events {
		if s.events[i].ID == id {
			s.events[i].Status = "confirmed"
			if err := s.saveLocked(); err != nil {
				return Event{}, err
			}
			return s.events[i], nil
		}
	}
	return Event{}, fmt.Errorf("event %s not found", id)
}

func (s *Store) customers() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	seen := map[string]bool{}
	out := []string{}
	for _, ev := range s.events {
		if !seen[ev.CustomerID] {
			seen[ev.CustomerID] = true
			out = append(out, ev.CustomerID)
		}
	}
	sort.Strings(out)
	return out
}

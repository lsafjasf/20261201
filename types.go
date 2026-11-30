package main

import "time"

// Participant is a directory entry: one person, one calendar, one home timezone.
type Participant struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	CalendarID string `json:"calendarId"`
	TimeZone   string `json:"timeZone"`
}

// BusyEvent is a busy block on a calendar (mock calendar tool data).
type BusyEvent struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Start     time.Time `json:"start"`
	End       time.Time `json:"end"`
	BookingID string    `json:"bookingId,omitempty"`
}

// Calendar is the mock calendar tool's per-person calendar.
type Calendar struct {
	ID       string      `json:"id"`
	Owner    string      `json:"owner"`
	TimeZone string      `json:"timeZone"`
	Events   []BusyEvent `json:"events"`
}

// Conflict describes why a participant cannot make a candidate slot.
type Conflict struct {
	ParticipantID   string    `json:"participantId"`
	ParticipantName string    `json:"participantName"`
	EventTitle      string    `json:"eventTitle"`
	Start           time.Time `json:"start"`
	End             time.Time `json:"end"`
	DuringPrep      bool      `json:"duringPrep"` // hit falls in the preparation buffer
	BookingID       string    `json:"bookingId,omitempty"`
}

// SlotCandidate is one suggested time slot with availability annotations.
type SlotCandidate struct {
	Start        time.Time  `json:"start"`
	End          time.Time  `json:"end"`
	PrepStart    time.Time  `json:"prepStart"` // preparation buffer begins here
	PrepMin      int        `json:"prepMinutes"`
	Available    bool       `json:"available"`
	OutsideHours []string   `json:"outsideHours,omitempty"` // participants outside working hours
	Conflicts    []Conflict `json:"conflicts"`
}

// AgendaItem is one line of the meeting agenda.
type AgendaItem struct {
	Title    string `json:"title"`
	Owner    string `json:"owner"`
	Duration int    `json:"durationMinutes"`
}

// Agenda belongs to a booking; MeetingStart is synced on reschedule.
type Agenda struct {
	BookingID    string       `json:"bookingId"`
	MeetingStart time.Time    `json:"meetingStart"`
	Items        []AgendaItem `json:"items"`
	UpdatedAt    time.Time    `json:"updatedAt"`
}

// Booking is a confirmed (or cancelled) meeting reservation.
type Booking struct {
	ID           string        `json:"id"`
	Title        string        `json:"title"`
	Participants []Participant `json:"participants"`
	Start        time.Time     `json:"start"`
	End          time.Time     `json:"end"`
	PrepMinutes  int           `json:"prepMinutes"`
	Status       string        `json:"status"` // confirmed | cancelled
	Agenda       []AgendaItem  `json:"agenda"`
	CreatedAt    time.Time     `json:"createdAt"`
	UpdatedAt    time.Time     `json:"updatedAt"`
}

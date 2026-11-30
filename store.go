package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

var ErrNotFound = errors.New("booking not found")

// Store persists bookings and agendas to JSON files.
type Store struct {
	mu       sync.Mutex
	dir      string
	bookings map[string]*Booking
	agendas  map[string]*Agenda
	seq      int
}

func NewStore(dir string) (*Store, error) {
	s := &Store{dir: dir, bookings: map[string]*Booking{}, agendas: map[string]*Agenda{}}
	if data, err := os.ReadFile(filepath.Join(dir, "bookings.json")); err == nil {
		var list []*Booking
		if err := json.Unmarshal(data, &list); err != nil {
			return nil, fmt.Errorf("parse bookings.json: %w", err)
		}
		for _, b := range list {
			s.bookings[b.ID] = b
		}
	}
	if data, err := os.ReadFile(filepath.Join(dir, "agendas.json")); err == nil {
		var list []*Agenda
		if err := json.Unmarshal(data, &list); err != nil {
			return nil, fmt.Errorf("parse agendas.json: %w", err)
		}
		for _, a := range list {
			s.agendas[a.BookingID] = a
		}
	}
	s.seq = len(s.bookings)
	return s, nil
}

func (s *Store) saveLocked() error {
	bookings := make([]*Booking, 0, len(s.bookings))
	for _, b := range s.bookings {
		bookings = append(bookings, b)
	}
	sort.Slice(bookings, func(i, j int) bool { return bookings[i].ID < bookings[j].ID })
	agendas := make([]*Agenda, 0, len(s.agendas))
	for _, a := range s.agendas {
		agendas = append(agendas, a)
	}
	sort.Slice(agendas, func(i, j int) bool { return agendas[i].BookingID < agendas[j].BookingID })
	if err := writeJSON(filepath.Join(s.dir, "bookings.json"), bookings); err != nil {
		return err
	}
	return writeJSON(filepath.Join(s.dir, "agendas.json"), agendas)
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (s *Store) Create(b *Booking, items []AgendaItem) (*Booking, *Agenda, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	b.ID = fmt.Sprintf("bk-%d-%04d", time.Now().Unix(), s.seq)
	b.Status = "confirmed"
	b.CreatedAt = time.Now().UTC()
	b.UpdatedAt = b.CreatedAt
	s.bookings[b.ID] = b
	ag := &Agenda{BookingID: b.ID, MeetingStart: b.Start, Items: items, UpdatedAt: b.CreatedAt}
	s.agendas[b.ID] = ag
	if err := s.saveLocked(); err != nil {
		return nil, nil, err
	}
	return b, ag, nil
}

func (s *Store) List() []*Booking {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Booking, 0, len(s.bookings))
	for _, b := range s.bookings {
		out = append(out, b)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Start.Before(out[j].Start) })
	return out
}

func (s *Store) Get(id string) (*Booking, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.bookings[id]
	if !ok {
		return nil, ErrNotFound
	}
	return b, nil
}

// Reschedule moves a booking and syncs the agenda's meeting start.
func (s *Store) Reschedule(id string, start, end time.Time) (*Booking, *Agenda, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.bookings[id]
	if !ok {
		return nil, nil, ErrNotFound
	}
	b.Start = start.UTC()
	b.End = end.UTC()
	b.UpdatedAt = time.Now().UTC()
	ag, ok := s.agendas[id]
	if !ok {
		ag = &Agenda{BookingID: id}
		s.agendas[id] = ag
	}
	ag.MeetingStart = b.Start // agenda stays in sync with the new time
	ag.UpdatedAt = b.UpdatedAt
	if err := s.saveLocked(); err != nil {
		return nil, nil, err
	}
	return b, ag, nil
}

func (s *Store) Cancel(id string) (*Booking, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.bookings[id]
	if !ok {
		return nil, ErrNotFound
	}
	b.Status = "cancelled"
	b.UpdatedAt = time.Now().UTC()
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	return b, nil
}

func (s *Store) AgendaFor(id string) *Agenda {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.agendas[id]
}

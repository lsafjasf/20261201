package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type Recipient struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

type Draft struct {
	ID           string      `json:"id"`
	To           []Recipient `json:"to"`
	Cc           []Recipient `json:"cc"`
	Body         string      `json:"body"`
	Subject      string      `json:"subject"`
	SubjectStale bool        `json:"subjectStale"`
	UpdatedAt    time.Time   `json:"updatedAt"`
}

type HistoryEntry struct {
	ID           string      `json:"id"`
	Subject      string      `json:"subject"`
	To           []Recipient `json:"to"`
	BodyExcerpt  string      `json:"bodyExcerpt"`
	Source       string      `json:"source"`
	Sources      []string    `json:"sources,omitempty"`
	AdoptedCount int         `json:"adoptedCount"`
	CreatedAt    time.Time   `json:"createdAt"`
}

type Data struct {
	Version int            `json:"version"`
	Draft   Draft          `json:"draft"`
	History []HistoryEntry `json:"history"`
}

type DraftUpdate struct {
	To           []Recipient `json:"to"`
	Cc           []Recipient `json:"cc"`
	Body         string      `json:"body"`
	Subject      string      `json:"subject"`
	SubjectStale *bool       `json:"subjectStale"`
}

type AdoptRequest struct {
	Subject string      `json:"subject"`
	Body    string      `json:"body"`
	To      []Recipient `json:"to"`
	Cc      []Recipient `json:"cc"`
	Sources []string    `json:"sources"`
	TopicID string      `json:"topicId"`
}

type Store struct {
	mu   sync.RWMutex
	path string
	data Data
}

func Open(path string) (*Store, error) {
	store := &Store{path: path}
	content, err := os.ReadFile(path)
	switch {
	case err == nil:
		if err := json.Unmarshal(content, &store.data); err != nil {
			return nil, fmt.Errorf("decode store: %w", err)
		}
		if store.data.Version == 0 {
			store.data.Version = 1
		}
	case errors.Is(err, os.ErrNotExist):
		store.data = seedData()
		if err := store.persist(store.data); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("read store: %w", err)
	}
	return store, nil
}

func (s *Store) Snapshot() Data {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneData(s.data)
}

func (s *Store) SaveDraft(update DraftUpdate) (Draft, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	next := cloneData(s.data)
	bodyChanged := strings.TrimSpace(next.Draft.Body) != strings.TrimSpace(update.Body)
	subjectChanged := strings.TrimSpace(next.Draft.Subject) != strings.TrimSpace(update.Subject)
	next.Draft.To = cloneRecipients(update.To)
	next.Draft.Cc = cloneRecipients(update.Cc)
	next.Draft.Body = update.Body
	next.Draft.Subject = strings.TrimSpace(update.Subject)
	if update.SubjectStale != nil {
		next.Draft.SubjectStale = *update.SubjectStale
	} else if subjectChanged {
		next.Draft.SubjectStale = false
	} else if bodyChanged && next.Draft.Subject != "" {
		next.Draft.SubjectStale = true
	}
	next.Draft.UpdatedAt = time.Now().UTC()
	if err := s.persist(next); err != nil {
		return Draft{}, err
	}
	s.data = next
	return cloneDraft(next.Draft), nil
}

func (s *Store) Adopt(request AdoptRequest) (Draft, HistoryEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	subject := strings.TrimSpace(request.Subject)
	if subject == "" {
		return Draft{}, HistoryEntry{}, errors.New("subject is required")
	}
	next := cloneData(s.data)
	now := time.Now().UTC()
	next.Draft.Subject = subject
	next.Draft.SubjectStale = false
	next.Draft.Body = request.Body
	next.Draft.To = cloneRecipients(request.To)
	next.Draft.Cc = cloneRecipients(request.Cc)
	next.Draft.UpdatedAt = now

	entry := HistoryEntry{
		Subject:      subject,
		To:           cloneRecipients(request.To),
		BodyExcerpt:  excerpt(request.Body, 72),
		Source:       "已采用",
		Sources:      append([]string(nil), request.Sources...),
		AdoptedCount: 1,
		CreatedAt:    now,
	}

	index := findHistory(next.History, subject, request.To)
	if index >= 0 {
		next.History[index].AdoptedCount++
		next.History[index].CreatedAt = now
		next.History[index].BodyExcerpt = entry.BodyExcerpt
		next.History[index].Sources = entry.Sources
		entry = next.History[index]
	} else {
		entry.ID = nextID(next.History)
		next.History = append(next.History, entry)
	}
	if err := s.persist(next); err != nil {
		return Draft{}, HistoryEntry{}, err
	}
	s.data = next
	return cloneDraft(next.Draft), entry, nil
}

func (s *Store) History(query string) []HistoryEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()

	terms := strings.Fields(strings.ToLower(strings.TrimSpace(query)))
	result := make([]HistoryEntry, 0, len(s.data.History))
	for _, item := range s.data.History {
		if historyMatches(item, terms) {
			result = append(result, item)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].CreatedAt.After(result[j].CreatedAt)
	})
	return result
}

func (s *Store) HistoryByIDs(ids []string) []HistoryEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()

	wanted := make(map[string]bool, len(ids))
	for _, id := range ids {
		wanted[id] = true
	}
	result := make([]HistoryEntry, 0, len(ids))
	for _, id := range ids {
		for _, item := range s.data.History {
			if item.ID == id && wanted[id] {
				result = append(result, item)
				delete(wanted, id)
				break
			}
		}
	}
	return result
}

func (s *Store) persist(data Data) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return fmt.Errorf("create data directory: %w", err)
	}
	encoded, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return fmt.Errorf("encode store: %w", err)
	}
	temp := s.path + ".tmp"
	if err := os.WriteFile(temp, append(encoded, '\n'), 0o644); err != nil {
		return fmt.Errorf("write store: %w", err)
	}
	if err := os.Rename(temp, s.path); err != nil {
		return fmt.Errorf("replace store: %w", err)
	}
	return nil
}

func historyMatches(item HistoryEntry, terms []string) bool {
	if len(terms) == 0 {
		return true
	}
	haystack := strings.ToLower(item.Subject + " " + item.BodyExcerpt + " " + item.Source)
	for _, person := range item.To {
		haystack += " " + strings.ToLower(person.Name+" "+person.Email)
	}
	for _, term := range terms {
		if !strings.Contains(haystack, term) {
			return false
		}
	}
	return true
}

func findHistory(items []HistoryEntry, subject string, to []Recipient) int {
	for i, item := range items {
		if strings.EqualFold(strings.TrimSpace(item.Subject), subject) && sameRecipients(item.To, to) {
			return i
		}
	}
	return -1
}

func sameRecipients(left, right []Recipient) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if !strings.EqualFold(left[i].Email, right[i].Email) {
			return false
		}
	}
	return true
}

func nextID(items []HistoryEntry) string {
	max := 0
	for _, item := range items {
		var number int
		if _, err := fmt.Sscanf(item.ID, "h-%04d", &number); err == nil && number > max {
			max = number
		}
	}
	return fmt.Sprintf("h-%04d", max+1)
}

func excerpt(value string, limit int) string {
	value = strings.Join(strings.Fields(value), " ")
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit]) + "…"
}

func cloneData(data Data) Data {
	cloned := data
	cloned.Draft = cloneDraft(data.Draft)
	cloned.History = make([]HistoryEntry, len(data.History))
	copy(cloned.History, data.History)
	for i := range cloned.History {
		cloned.History[i].To = cloneRecipients(data.History[i].To)
		cloned.History[i].Sources = append([]string(nil), data.History[i].Sources...)
	}
	return cloned
}

func cloneDraft(draft Draft) Draft {
	draft.To = cloneRecipients(draft.To)
	draft.Cc = cloneRecipients(draft.Cc)
	return draft
}

func cloneRecipients(recipients []Recipient) []Recipient {
	cloned := make([]Recipient, len(recipients))
	copy(cloned, recipients)
	return cloned
}

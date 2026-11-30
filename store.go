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

type Survey struct {
	ID           string    `json:"id"`
	CustomerID   string    `json:"customer_id"`
	CustomerName string    `json:"customer_name"`
	Score        int       `json:"score"`
	Comment      string    `json:"comment"`
	CreatedAt    time.Time `json:"created_at"`
}

type ActionItem struct {
	Text string `json:"text"`
	Done bool   `json:"done"`
}

type Note struct {
	Author    string    `json:"author"`
	Text      string    `json:"text"`
	CreatedAt time.Time `json:"created_at"`
}

type Task struct {
	ID           string       `json:"id"`
	SurveyID     string       `json:"survey_id"` // 关联的原始调查
	CustomerID   string       `json:"customer_id"`
	CustomerName string       `json:"customer_name"`
	Status       string       `json:"status"` // open / closed
	Owner        string       `json:"owner"`
	Reasons      []string     `json:"reasons"`
	LastContact  string       `json:"last_contact"`
	Commitments  []string     `json:"commitments"`
	Actions      []ActionItem `json:"actions"`
	Notes        []Note       `json:"notes"`
	FeedbackIDs  []string     `json:"feedback_ids"` // 去重后合并的各轮反馈
	ReopenCount  int          `json:"reopen_count"`
	CreatedAt    time.Time    `json:"created_at"`
	UpdatedAt    time.Time    `json:"updated_at"`
	ClosedAt     *time.Time   `json:"closed_at,omitempty"`
}

type Store struct {
	mu      sync.Mutex
	dir     string
	Surveys []Survey `json:"surveys"`
	Tasks   []Task   `json:"tasks"`
	seq     int
}

func NewStore(dir string) (*Store, error) {
	s := &Store{dir: dir}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "store.json")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, s); err != nil {
		return nil, fmt.Errorf("load store: %w", err)
	}
	return s, nil
}

func (s *Store) saveLocked() error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(s.dir, "store.json.tmp")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(s.dir, "store.json"))
}

func (s *Store) nextIDLocked(prefix string) string {
	s.seq++
	return fmt.Sprintf("%s-%d-%04d", prefix, time.Now().Unix(), s.seq)
}

func (s *Store) AddSurvey(sv Survey) (Survey, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sv.ID = s.nextIDLocked("sv")
	sv.CreatedAt = time.Now()
	s.Surveys = append(s.Surveys, sv)
	return sv, s.saveLocked()
}

func (s *Store) FindTaskByCustomer(customerID string) *Task {
	for i := range s.Tasks {
		if s.Tasks[i].CustomerID == customerID {
			return &s.Tasks[i]
		}
	}
	return nil
}

func (s *Store) FindTask(id string) *Task {
	for i := range s.Tasks {
		if s.Tasks[i].ID == id {
			return &s.Tasks[i]
		}
	}
	return nil
}

func (s *Store) ListTasks() []Task {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Task, len(s.Tasks))
	copy(out, s.Tasks)
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	return out
}

func (s *Store) ListSurveys() []Survey {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Survey, len(s.Surveys))
	copy(out, s.Surveys)
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

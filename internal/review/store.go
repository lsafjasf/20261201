package review

import (
	"crypto/rand"
	"encoding/hex"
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

var (
	ErrNotFound         = errors.New("review task or finding not found")
	ErrConflict         = errors.New("review task is not in a valid state")
	ErrInvalidDecision  = errors.New("decision must be accepted or ignored")
	ErrInvalidTaskInput = errors.New("invalid review task input")
)

type Store struct {
	mu    sync.RWMutex
	path  string
	tasks map[string]Task
	now   func() time.Time
}

type persistedStore struct {
	SchemaVersion int    `json:"schemaVersion"`
	Tasks         []Task `json:"tasks"`
}

func NewStore(path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("store path is required")
	}

	store := &Store{
		path:  path,
		tasks: make(map[string]Task),
		now:   time.Now,
	}
	if err := store.load(); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *Store) load() error {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read review store: %w", err)
	}

	var persisted persistedStore
	if err := json.Unmarshal(data, &persisted); err != nil {
		return fmt.Errorf("decode review store: %w", err)
	}
	if persisted.SchemaVersion != 1 {
		return fmt.Errorf("unsupported review store schema version %d", persisted.SchemaVersion)
	}

	for _, task := range persisted.Tasks {
		if task.ID == "" {
			return errors.New("review store contains a task without an id")
		}
		if _, exists := s.tasks[task.ID]; exists {
			return fmt.Errorf("review store contains duplicate task id %q", task.ID)
		}
		for i := range task.Findings {
			if task.Findings[i].Decision == "" {
				task.Findings[i].Decision = DecisionPending
			}
		}
		if task.Findings == nil {
			task.Findings = []Finding{}
		}
		s.tasks[task.ID] = task
	}
	return nil
}

func (s *Store) CreateTask(input CreateTaskInput) (Task, error) {
	input.Repository = strings.TrimSpace(input.Repository)
	input.Branch = strings.TrimSpace(input.Branch)
	input.Baseline = strings.TrimSpace(input.Baseline)
	if input.Repository == "" || len(input.Repository) > 500 {
		return Task{}, fmt.Errorf("%w: repository is required and must be at most 500 bytes", ErrInvalidTaskInput)
	}
	if input.Branch == "" || len(input.Branch) > 200 {
		return Task{}, fmt.Errorf("%w: branch is required and must be at most 200 bytes", ErrInvalidTaskInput)
	}
	if input.Baseline == "" || len(input.Baseline) > 200 {
		return Task{}, fmt.Errorf("%w: baseline is required and must be at most 200 bytes", ErrInvalidTaskInput)
	}

	id, err := randomID("rev")
	if err != nil {
		return Task{}, err
	}
	now := s.now().UTC()
	task := Task{
		ID:         id,
		Repository: input.Repository,
		Branch:     input.Branch,
		Baseline:   input.Baseline,
		Status:     StatusQueued,
		Findings:   []Finding{},
		CreatedAt:  now,
		UpdatedAt:  now,
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.tasks[id] = task
	if err := s.saveLocked(); err != nil {
		delete(s.tasks, id)
		return Task{}, err
	}
	return cloneTask(task), nil
}

func (s *Store) GetTask(id string) (Task, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	task, ok := s.tasks[id]
	if !ok {
		return Task{}, ErrNotFound
	}
	return cloneTask(task), nil
}

func (s *Store) ListTasks() []Task {
	s.mu.RLock()
	defer s.mu.RUnlock()

	tasks := make([]Task, 0, len(s.tasks))
	for _, task := range s.tasks {
		tasks = append(tasks, cloneTask(task))
	}
	sort.Slice(tasks, func(i, j int) bool {
		if tasks[i].CreatedAt.Equal(tasks[j].CreatedAt) {
			return tasks[i].ID > tasks[j].ID
		}
		return tasks[i].CreatedAt.After(tasks[j].CreatedAt)
	})
	return tasks
}

func (s *Store) ClaimNextTask() (Task, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var next *Task
	for _, current := range s.tasks {
		if current.Status != StatusQueued {
			continue
		}
		if next == nil || current.CreatedAt.Before(next.CreatedAt) ||
			(current.CreatedAt.Equal(next.CreatedAt) && current.ID < next.ID) {
			candidate := current
			next = &candidate
		}
	}
	if next == nil {
		return Task{}, false, nil
	}

	previous := *next
	now := s.now().UTC()
	next.Status = StatusProcessing
	next.StartedAt = &now
	next.UpdatedAt = now
	s.tasks[next.ID] = *next
	if err := s.saveLocked(); err != nil {
		s.tasks[next.ID] = previous
		return Task{}, false, err
	}
	return cloneTask(*next), true, nil
}

func (s *Store) CompleteTask(id string, findings []Finding) (Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	task, ok := s.tasks[id]
	if !ok {
		return Task{}, ErrNotFound
	}
	if task.Status != StatusProcessing {
		return Task{}, ErrConflict
	}

	now := s.now().UTC()
	normalized := make([]Finding, 0, len(findings))
	for _, finding := range findings {
		id, err := randomID("finding")
		if err != nil {
			return Task{}, err
		}
		finding.ID = id
		finding.Decision = DecisionPending
		finding.DecidedAt = nil
		normalized = append(normalized, finding)
	}

	previous := task
	task.Status = StatusCompleted
	task.Findings = normalized
	task.Error = ""
	task.CompletedAt = &now
	task.UpdatedAt = now
	s.tasks[id] = task
	if err := s.saveLocked(); err != nil {
		s.tasks[id] = previous
		return Task{}, err
	}
	return cloneTask(task), nil
}

func (s *Store) FailTask(id string, message string) (Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	task, ok := s.tasks[id]
	if !ok {
		return Task{}, ErrNotFound
	}
	if task.Status != StatusProcessing {
		return Task{}, ErrConflict
	}

	previous := task
	now := s.now().UTC()
	task.Status = StatusFailed
	task.Error = message
	task.UpdatedAt = now
	s.tasks[id] = task
	if err := s.saveLocked(); err != nil {
		s.tasks[id] = previous
		return Task{}, err
	}
	return cloneTask(task), nil
}

func (s *Store) SetFindingDecision(taskID, findingID string, decision Decision) (Task, Finding, error) {
	if decision != DecisionAccepted && decision != DecisionIgnored {
		return Task{}, Finding{}, ErrInvalidDecision
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	task, ok := s.tasks[taskID]
	if !ok {
		return Task{}, Finding{}, ErrNotFound
	}
	if task.Status != StatusCompleted {
		return Task{}, Finding{}, ErrConflict
	}

	index := -1
	for i := range task.Findings {
		if task.Findings[i].ID == findingID {
			index = i
			break
		}
	}
	if index == -1 {
		return Task{}, Finding{}, ErrNotFound
	}
	if task.Findings[index].Decision == decision {
		return cloneTask(task), task.Findings[index], nil
	}

	previous := task
	now := s.now().UTC()
	task.Findings[index].Decision = decision
	task.Findings[index].DecidedAt = &now
	task.UpdatedAt = now
	s.tasks[taskID] = task
	if err := s.saveLocked(); err != nil {
		s.tasks[taskID] = previous
		return Task{}, Finding{}, err
	}
	return cloneTask(task), task.Findings[index], nil
}

func (s *Store) RequeueInterrupted() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	changed := false
	now := s.now().UTC()
	for id, task := range s.tasks {
		if task.Status != StatusProcessing {
			continue
		}
		task.Status = StatusQueued
		task.StartedAt = nil
		task.UpdatedAt = now
		s.tasks[id] = task
		changed = true
	}
	if !changed {
		return nil
	}
	return s.saveLocked()
}

func (s *Store) saveLocked() error {
	tasks := make([]Task, 0, len(s.tasks))
	for _, task := range s.tasks {
		tasks = append(tasks, cloneTask(task))
	}
	sort.Slice(tasks, func(i, j int) bool {
		if tasks[i].CreatedAt.Equal(tasks[j].CreatedAt) {
			return tasks[i].ID < tasks[j].ID
		}
		return tasks[i].CreatedAt.Before(tasks[j].CreatedAt)
	})

	data, err := json.MarshalIndent(persistedStore{
		SchemaVersion: 1,
		Tasks:         tasks,
	}, "", "  ")
	if err != nil {
		return fmt.Errorf("encode review store: %w", err)
	}
	data = append(data, '\n')

	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create review store directory: %w", err)
	}
	temp, err := os.CreateTemp(dir, ".review-store-*.tmp")
	if err != nil {
		return fmt.Errorf("create review store temp file: %w", err)
	}
	tempName := temp.Name()
	defer os.Remove(tempName)

	if err := temp.Chmod(0o644); err != nil {
		temp.Close()
		return fmt.Errorf("set review store permissions: %w", err)
	}
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return fmt.Errorf("write review store: %w", err)
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return fmt.Errorf("sync review store: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("close review store: %w", err)
	}
	if err := os.Rename(tempName, s.path); err != nil {
		return fmt.Errorf("replace review store: %w", err)
	}
	return nil
}

func randomID(prefix string) (string, error) {
	raw := make([]byte, 10)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate id: %w", err)
	}
	return prefix + "_" + hex.EncodeToString(raw), nil
}

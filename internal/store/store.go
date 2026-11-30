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

	"content-calendar/internal/model"
)

var (
	ErrNotFound    = errors.New("task not found")
	ErrDuplicateID = errors.New("task id already exists")
	ErrUnknownDep  = errors.New("dependency points to unknown task")
	ErrSelfDep     = errors.New("task cannot depend on itself")
	ErrCycle       = errors.New("dependency cycle detected")
)

// DB is the JSON-file backed task database.
type DB struct {
	mu    sync.RWMutex
	path  string
	tasks map[string]*model.Task
	order []string
}

type diskFormat struct {
	Version int           `json:"version"`
	Tasks   []*model.Task `json:"tasks"`
}

// Open loads the JSON file, creating and seeding it on first use.
func Open(path string) (*DB, error) {
	db := &DB{path: path, tasks: map[string]*model.Task{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		db.tasks, db.order = seedTasks()
		if err := db.persistLocked(); err != nil {
			return nil, err
		}
		return db, nil
	}
	if err != nil {
		return nil, err
	}
	var disk diskFormat
	if err := json.Unmarshal(data, &disk); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	for _, t := range disk.Tasks {
		if t.Dependencies == nil {
			t.Dependencies = []string{}
		}
		db.tasks[t.ID] = t
		db.order = append(db.order, t.ID)
	}
	return db, nil
}

// persistLocked writes atomically: temp file + rename. Caller must hold mu.
func (db *DB) persistLocked() error {
	disk := diskFormat{Version: 1, Tasks: db.sortedLocked()}
	data, err := json.MarshalIndent(disk, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(db.path), 0o755); err != nil {
		return err
	}
	tmp := db.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, db.path)
}

func (db *DB) sortedLocked() []*model.Task {
	out := make([]*model.Task, 0, len(db.order))
	for _, id := range db.order {
		if t, ok := db.tasks[id]; ok {
			out = append(out, clone(t))
		}
	}
	return out
}

func clone(t *model.Task) *model.Task {
	cp := *t
	cp.Dependencies = append([]string{}, t.Dependencies...)
	cp.Tags = append([]string{}, t.Tags...)
	return &cp
}

// List returns all tasks ordered by planned date then id.
func (db *DB) List() []*model.Task {
	db.mu.RLock()
	defer db.mu.RUnlock()
	out := db.sortedLocked()
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].PlannedDate == out[j].PlannedDate {
			return out[i].ID < out[j].ID
		}
		return out[i].PlannedDate < out[j].PlannedDate
	})
	return out
}

// Get returns a defensive copy of one task.
func (db *DB) Get(id string) (*model.Task, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	t, ok := db.tasks[id]
	if !ok {
		return nil, ErrNotFound
	}
	return clone(t), nil
}

// validateDepsLocked checks references, self-dependency and DAG cycles.
func (db *DB) validateDepsLocked(selfID string, deps []string) error {
	seen := map[string]bool{}
	for _, dep := range deps {
		if dep == selfID {
			return ErrSelfDep
		}
		if seen[dep] {
			continue
		}
		seen[dep] = true
		if _, ok := db.tasks[dep]; !ok {
			return fmt.Errorf("%w: %s", ErrUnknownDep, dep)
		}
	}
	if db.hasCycleLocked(selfID, deps) {
		return ErrCycle
	}
	return nil
}

// hasCycleLocked walks the graph treating selfID as having the new deps.
func (db *DB) hasCycleLocked(selfID string, newDeps []string) bool {
	adj := map[string][]string{}
	for id, t := range db.tasks {
		if id == selfID {
			adj[id] = newDeps
			continue
		}
		adj[id] = t.Dependencies
	}
	const (
		white = 0
		gray  = 1
		black = 2
	)
	color := map[string]int{}
	var visit func(string) bool
	visit = func(id string) bool {
		switch color[id] {
		case gray:
			return true
		case black:
			return false
		}
		color[id] = gray
		for _, next := range adj[id] {
			if visit(next) {
				return true
			}
		}
		color[id] = black
		return false
	}
	for id := range adj {
		if color[id] == white && visit(id) {
			return true
		}
	}
	return false
}

func validDate(s string) error {
	if s == "" {
		return errors.New("plannedDate is required")
	}
	_, err := time.Parse(model.DateLayout, s)
	return err
}

func normalizeDeps(in []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, d := range in {
		d = strings.TrimSpace(d)
		if d == "" || seen[d] {
			continue
		}
		seen[d] = true
		out = append(out, d)
	}
	return out
}

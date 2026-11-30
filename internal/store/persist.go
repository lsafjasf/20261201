package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"faqcluster/internal/model"
)

// atomicWrite writes data to a temp file in the same directory, fsyncs it and
// renames it over path, so readers never see a partially written file.
func atomicWrite(path string, data []byte) error {
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

func atomicWriteJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(path, data)
}

// validate checks referential integrity before a state is committed.
func validate(st *model.State) error {
	for id, q := range st.Questions {
		g, ok := st.Groups[q.GroupID]
		if !ok {
			return fmt.Errorf("question %s points to missing group %s", id, q.GroupID)
		}
		found := false
		for _, qid := range g.QuestionIDs {
			if qid == id {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("question %s not listed in group %s", id, g.ID)
		}
	}
	for _, g := range st.Groups {
		seen := map[string]bool{}
		for _, qid := range g.QuestionIDs {
			if seen[qid] {
				return fmt.Errorf("group %s lists question %s twice", g.ID, qid)
			}
			seen[qid] = true
			if _, ok := st.Questions[qid]; !ok {
				return fmt.Errorf("group %s lists unknown question %s", g.ID, qid)
			}
		}
	}
	return nil
}

// pruneLocked keeps only the newest maxHistory snapshots on disk.
func (s *Store) pruneLocked() {
	if len(s.history) <= maxHistory {
		return
	}
	drop := s.history[:len(s.history)-maxHistory]
	s.history = s.history[len(s.history)-maxHistory:]
	for _, e := range drop {
		os.Remove(filepath.Join(s.dir, historyDir, fmt.Sprintf("v%d.json", e.Version)))
	}
}

// Rollback restores the state captured at the given version. The rollback
// itself is committed as a new version, so it can be undone as well.
func (s *Store) Rollback(version int) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := os.ReadFile(filepath.Join(s.dir, historyDir, fmt.Sprintf("v%d.json", version)))
	if errors.Is(err, os.ErrNotExist) {
		return ErrVersionNotFound
	}
	if err != nil {
		return err
	}
	var st model.State
	if err := json.Unmarshal(data, &st); err != nil {
		return fmt.Errorf("corrupt snapshot v%d: %w", version, err)
	}
	st.Version = s.state.Version + 1
	st.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	return s.commitLocked(&st, "rollback", fmt.Sprintf("回退到版本 v%d", version))
}

// Versions lists the versions that still have snapshots on disk.
func (s *Store) Versions() []int {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []int
	for _, e := range s.history {
		out = append(out, e.Version)
	}
	sort.Ints(out)
	return out
}

package store

import (
	"fmt"
	"time"

	"content-calendar/internal/model"
)

// TaskInput carries editable fields from the API layer.
type TaskInput struct {
	Title        string         `json:"title"`
	Type         model.TaskType `json:"type"`
	Status       model.Status   `json:"status"`
	Activity     string         `json:"activity"`
	Owner        string         `json:"owner"`
	Channel      string         `json:"channel"`
	PlannedDate  string         `json:"plannedDate"`
	Dependencies []string       `json:"dependencies"`
	Tags         []string       `json:"tags"`
	Note         string         `json:"note"`
}

// Create inserts a new task with a server-generated id.
func (db *DB) Create(in TaskInput) (*model.Task, error) {
	if in.Title == "" {
		return nil, fmt.Errorf("title is required")
	}
	if err := validDate(in.PlannedDate); err != nil {
		return nil, err
	}
	in.Dependencies = normalizeDeps(in.Dependencies)

	db.mu.Lock()
	defer db.mu.Unlock()
	if err := db.validateDepsLocked("", in.Dependencies); err != nil {
		return nil, err
	}
	id := db.nextIDLocked()
	t := &model.Task{
		ID:           id,
		Title:        in.Title,
		Type:         in.Type,
		Status:       defaultStatus(in.Status),
		Activity:     in.Activity,
		Owner:        in.Owner,
		Channel:      in.Channel,
		PlannedDate:  in.PlannedDate,
		OriginalDate: in.PlannedDate,
		Dependencies: in.Dependencies,
		Tags:         append([]string{}, in.Tags...),
		Note:         in.Note,
		UpdatedAt:    time.Now().UTC(),
	}
	db.tasks[id] = t
	db.order = append(db.order, id)
	if err := db.persistLocked(); err != nil {
		delete(db.tasks, id)
		db.order = db.order[:len(db.order)-1]
		return nil, err
	}
	return clone(t), nil
}

// Update replaces editable fields. LockedDate is managed separately.
func (db *DB) Update(id string, in TaskInput) (*model.Task, error) {
	if in.Title == "" {
		return nil, fmt.Errorf("title is required")
	}
	if err := validDate(in.PlannedDate); err != nil {
		return nil, err
	}
	in.Dependencies = normalizeDeps(in.Dependencies)

	db.mu.Lock()
	defer db.mu.Unlock()
	t, ok := db.tasks[id]
	if !ok {
		return nil, ErrNotFound
	}
	if err := db.validateDepsLocked(id, in.Dependencies); err != nil {
		return nil, err
	}
	t.Title = in.Title
	t.Type = in.Type
	t.Status = defaultStatus(in.Status)
	t.Activity = in.Activity
	t.Owner = in.Owner
	t.Channel = in.Channel
	t.PlannedDate = in.PlannedDate
	if t.OriginalDate == "" {
		t.OriginalDate = in.PlannedDate
	}
	t.Dependencies = in.Dependencies
	t.Tags = append([]string{}, in.Tags...)
	t.Note = in.Note
	t.UpdatedAt = time.Now().UTC()
	if err := db.persistLocked(); err != nil {
		return nil, err
	}
	return clone(t), nil
}

// Delete removes a task and any dependency references pointing at it.
func (db *DB) Delete(id string) error {
	db.mu.Lock()
	defer db.mu.Unlock()
	if _, ok := db.tasks[id]; !ok {
		return ErrNotFound
	}
	delete(db.tasks, id)
	for i, oid := range db.order {
		if oid == id {
			db.order = append(db.order[:i], db.order[i+1:]...)
			break
		}
	}
	for _, t := range db.tasks {
		filtered := t.Dependencies[:0]
		for _, dep := range t.Dependencies {
			if dep != id {
				filtered = append(filtered, dep)
			}
		}
		t.Dependencies = append([]string{}, filtered...)
	}
	return db.persistLocked()
}

// SetLock pins or releases a date. With lock=true the given date (falling
// back to the current planned date) becomes the human-locked date.
func (db *DB) SetLock(id string, lock bool, date string) (*model.Task, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	t, ok := db.tasks[id]
	if !ok {
		return nil, ErrNotFound
	}
	if lock {
		if date == "" {
			date = t.PlannedDate
		}
		if err := validDate(date); err != nil {
			return nil, err
		}
		t.LockedDate = date
		t.PlannedDate = date
	} else {
		t.LockedDate = ""
	}
	t.UpdatedAt = time.Now().UTC()
	if err := db.persistLocked(); err != nil {
		return nil, err
	}
	return clone(t), nil
}

// DateMove is one entry of an apply-suggestions request.
type DateMove struct {
	TaskID string `json:"taskId"`
	Date   string `json:"date"`
}

// ApplyDates updates planned dates for unlocked tasks only. Locked tasks in
// the request are skipped and returned in skipped. OriginalDate is preserved
// on the first cross-week move.
func (db *DB) ApplyDates(moves []DateMove) (applied []string, skipped []string, err error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	for _, m := range moves {
		if err := validDate(m.Date); err != nil {
			return nil, nil, err
		}
		t, ok := db.tasks[m.TaskID]
		if !ok {
			return nil, nil, fmt.Errorf("%w: %s", ErrNotFound, m.TaskID)
		}
		if t.IsLocked() {
			skipped = append(skipped, m.TaskID)
			continue
		}
		t.PlannedDate = m.Date
		if t.OriginalDate == "" {
			t.OriginalDate = m.Date
		}
		t.UpdatedAt = time.Now().UTC()
		applied = append(applied, m.TaskID)
	}
	if err := db.persistLocked(); err != nil {
		return nil, nil, err
	}
	return applied, skipped, nil
}

func defaultStatus(s model.Status) model.Status {
	if s == "" {
		return model.StatusPlanned
	}
	return s
}

func (db *DB) nextIDLocked() string {
	max := 0
	for id := range db.tasks {
		var n int
		if _, err := fmt.Sscanf(id, "T%03d", &n); err == nil && n > max {
			max = n
		}
	}
	return fmt.Sprintf("T%03d", max+1)
}

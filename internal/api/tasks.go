package api

import (
	"net/http"
	"strings"

	"content-calendar/internal/model"
	"content-calendar/internal/store"
)

// filters carries query-string filtering for task lists.
type filters struct {
	q        string
	type_    string
	status   string
	activity string
	owner    string
	locked   string
	from     string
	to       string
}

func parseFilters(r *http.Request) filters {
	q := r.URL.Query()
	return filters{
		q:        strings.ToLower(strings.TrimSpace(q.Get("q"))),
		type_:    q.Get("type"),
		status:   q.Get("status"),
		activity: q.Get("activity"),
		owner:    q.Get("owner"),
		locked:   q.Get("locked"),
		from:     q.Get("from"),
		to:       q.Get("to"),
	}
}

func (f filters) match(t *model.Task) bool {
	if f.type_ != "" && string(t.Type) != f.type_ {
		return false
	}
	if f.status != "" && string(t.Status) != f.status {
		return false
	}
	if f.activity != "" && t.Activity != f.activity {
		return false
	}
	if f.owner != "" && t.Owner != f.owner {
		return false
	}
	if f.locked == "true" && !t.IsLocked() {
		return false
	}
	if f.locked == "false" && t.IsLocked() {
		return false
	}
	if f.from != "" && t.PlannedDate < f.from {
		return false
	}
	if f.to != "" && t.PlannedDate > f.to {
		return false
	}
	if f.q != "" {
		hay := strings.ToLower(strings.Join([]string{
			t.ID, t.Title, t.Activity, t.Owner, t.Channel, t.Note,
			strings.Join(t.Tags, " "),
		}, " "))
		if !strings.Contains(hay, f.q) {
			return false
		}
	}
	return true
}

func (s *Server) listTasks(w http.ResponseWriter, r *http.Request) {
	f := parseFilters(r)
	out := []*model.Task{}
	for _, t := range s.db.List() {
		if f.match(t) {
			out = append(out, t)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"tasks": out, "count": len(out)})
}

func (s *Server) getTask(w http.ResponseWriter, r *http.Request) {
	t, err := s.db.Get(r.PathValue("id"))
	if err != nil {
		writeError(w, mapStoreError(err), err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) createTask(w http.ResponseWriter, r *http.Request) {
	var in store.TaskInput
	if !decode(w, r, &in) {
		return
	}
	t, err := s.db.Create(in)
	if err != nil {
		writeError(w, mapStoreError(err), err)
		return
	}
	writeJSON(w, http.StatusCreated, t)
}

func (s *Server) updateTask(w http.ResponseWriter, r *http.Request) {
	var in store.TaskInput
	if !decode(w, r, &in) {
		return
	}
	t, err := s.db.Update(r.PathValue("id"), in)
	if err != nil {
		writeError(w, mapStoreError(err), err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) deleteTask(w http.ResponseWriter, r *http.Request) {
	if err := s.db.Delete(r.PathValue("id")); err != nil {
		writeError(w, mapStoreError(err), err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type lockRequest struct {
	Locked bool   `json:"locked"`
	Date   string `json:"date"`
}

func (s *Server) setLock(w http.ResponseWriter, r *http.Request) {
	var req lockRequest
	if !decode(w, r, &req) {
		return
	}
	t, err := s.db.SetLock(r.PathValue("id"), req.Locked, req.Date)
	if err != nil {
		writeError(w, mapStoreError(err), err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

type applyDatesRequest struct {
	Moves []store.DateMove `json:"moves"`
}

func (s *Server) applyDates(w http.ResponseWriter, r *http.Request) {
	var req applyDatesRequest
	if !decode(w, r, &req) {
		return
	}
	applied, skipped, err := s.db.ApplyDates(req.Moves)
	if err != nil {
		writeError(w, mapStoreError(err), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"applied": applied, "skippedLocked": skipped})
}

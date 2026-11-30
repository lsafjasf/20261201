package api

import (
	"net/http"
	"strings"

	"content-calendar/internal/store"
)

type previewRequest struct {
	TaskID string `json:"taskId"`
	Date   string `json:"date"`
}

func (s *Server) preview(w http.ResponseWriter, r *http.Request) {
	var req previewRequest
	if !decode(w, r, &req) {
		return
	}
	result, err := s.engine.Preview(s.db.List(), req.TaskID, req.Date)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// applyReschedule previews then applies every unlocked suggestion in one
// call. Locked tasks are never overwritten and are reported back as skipped.
func (s *Server) applyReschedule(w http.ResponseWriter, r *http.Request) {
	var req previewRequest
	if !decode(w, r, &req) {
		return
	}
	result, err := s.engine.Preview(s.db.List(), req.TaskID, req.Date)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err)
		return
	}

	moves := []store.DateMove{{TaskID: req.TaskID, Date: req.Date}}
	trigger, tErr := s.db.Get(req.TaskID)
	if tErr != nil {
		writeError(w, mapStoreError(tErr), tErr)
		return
	}
	if trigger.IsLocked() {
		// Even the trigger itself is pinned: only show the suggestion.
		moves = moves[:0]
	}
	for _, ch := range result.Changes {
		moves = append(moves, store.DateMove{TaskID: ch.TaskID, Date: ch.SuggestedDate})
	}
	applied, skipped, err := s.db.ApplyDates(moves)
	if err != nil {
		writeError(w, mapStoreError(err), err)
		return
	}
	result.Applied = applied
	writeJSON(w, http.StatusOK, map[string]any{
		"preview":       result,
		"applied":       applied,
		"skippedLocked": skipped,
	})
}

func (s *Server) scan(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"warnings": s.engine.Scan(s.db.List())})
}

func (s *Server) listDeps(w http.ResponseWriter, r *http.Request) {
	edges := s.engine.ExportDeps(s.db.List())
	q := r.URL.Query()
	activity := q.Get("activity")
	search := q.Get("q")
	filtered := edges[:0]
	for _, e := range edges {
		if activity != "" && e.Activity != activity {
			continue
		}
		if search != "" && !containsFold(e.FromTitle+" "+e.ToTitle+" "+e.FromID+" "+e.ToID, search) {
			continue
		}
		filtered = append(filtered, e)
	}
	writeJSON(w, http.StatusOK, map[string]any{"edges": filtered, "count": len(filtered)})
}

func containsFold(haystack, needle string) bool {
	// Both sides are short dependency metadata; strings.Contains on
	// lower-cased input is sufficient for this mock.
	return len(needle) == 0 || strings.Contains(strings.ToLower(haystack), strings.ToLower(needle))
}

package main

import (
	"errors"
	"net/http"
	"time"
)

func (srv *server) listExceptions(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	srv.store.mu.RLock()
	defer srv.store.mu.RUnlock()
	out := make([]Exception, 0, len(srv.store.Exceptions))
	for _, e := range srv.store.Exceptions {
		if status == "" || e.Status == status {
			out = append(out, e)
		}
	}
	writeJSON(w, 200, out)
}

func (srv *server) createException(w http.ResponseWriter, r *http.Request) {
	var e Exception
	if err := decode(r, &e); err != nil {
		writeErr(w, 400, err)
		return
	}
	if e.RuleSetID == "" || e.RuleID == "" || e.Scope == "" || e.Reason == "" {
		writeErr(w, 400, errors.New("ruleSetId, ruleId, scope, reason are required"))
		return
	}
	srv.store.mu.Lock()
	defer srv.store.mu.Unlock()
	e.ID = srv.store.nextID("exc")
	e.Status = "pending"
	e.CreatedAt = time.Now()
	srv.store.Exceptions = append(srv.store.Exceptions, e)
	if err := srv.store.save(); err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 201, e)
}

// reviewException 由负责人批准或驳回例外申请。
func (srv *server) reviewException(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Action     string `json:"action"` // approve | reject
		ReviewedBy string `json:"reviewedBy"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, 400, err)
		return
	}
	if in.ReviewedBy == "" {
		writeErr(w, 400, errors.New("reviewedBy (负责人) is required"))
		return
	}
	srv.store.mu.Lock()
	defer srv.store.mu.Unlock()
	e, err := srv.store.findException(r.PathValue("id"))
	if err != nil {
		writeErr(w, 404, err)
		return
	}
	if e.Status != "pending" {
		writeErr(w, 409, errors.New("exception already reviewed"))
		return
	}
	switch in.Action {
	case "approve":
		e.Status = "approved"
	case "reject":
		e.Status = "rejected"
	default:
		writeErr(w, 400, errors.New("action must be approve or reject"))
		return
	}
	e.ReviewedBy = in.ReviewedBy
	e.ReviewedAt = time.Now()
	if err := srv.store.save(); err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, e)
}

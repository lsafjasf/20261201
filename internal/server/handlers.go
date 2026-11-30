package server

import (
	"errors"
	"net/http"

	"faqcluster/internal/cluster"
	"faqcluster/internal/store"
)

type importRequest struct {
	Questions []cluster.ImportItem `json:"questions"`
}

func (s *Server) handleImport(w http.ResponseWriter, r *http.Request) {
	var req importRequest
	if !decode(w, r, &req) {
		return
	}
	report, err := s.engine.Import(req.Questions)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

type mergeRequest struct {
	TargetID  string   `json:"targetId"`
	SourceIDs []string `json:"sourceIds"`
	Name      string   `json:"name"`
}

func (s *Server) handleMerge(w http.ResponseWriter, r *http.Request) {
	var req mergeRequest
	if !decode(w, r, &req) {
		return
	}
	if err := s.engine.Merge(req.TargetID, req.SourceIDs, req.Name); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type splitRequest struct {
	GroupID     string   `json:"groupId"`
	QuestionIDs []string `json:"questionIds"`
	Name        string   `json:"name"`
}

func (s *Server) handleSplit(w http.ResponseWriter, r *http.Request) {
	var req splitRequest
	if !decode(w, r, &req) {
		return
	}
	newID, err := s.engine.Split(req.GroupID, req.QuestionIDs, req.Name)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "newGroupId": newID})
}

type renameRequest struct {
	GroupID string `json:"groupId"`
	Name    string `json:"name"`
}

func (s *Server) handleRename(w http.ResponseWriter, r *http.Request) {
	var req renameRequest
	if !decode(w, r, &req) {
		return
	}
	if err := s.engine.Rename(req.GroupID, req.Name); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type groupRequest struct {
	GroupID string `json:"groupId"`
}

func (s *Server) handlePromote(w http.ResponseWriter, r *http.Request) {
	var req groupRequest
	if !decode(w, r, &req) {
		return
	}
	if err := s.engine.Promote(req.GroupID); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type rollbackRequest struct {
	Version int `json:"version"`
}

func (s *Server) handleRollback(w http.ResponseWriter, r *http.Request) {
	var req rollbackRequest
	if !decode(w, r, &req) {
		return
	}
	if err := s.store.Rollback(req.Version); err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, store.ErrVersionNotFound) {
			status = http.StatusNotFound
		}
		writeErr(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

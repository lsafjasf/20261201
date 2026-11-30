package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func (s *Server) getTask(w http.ResponseWriter, r *http.Request) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	t := s.store.FindTask(r.PathValue("id"))
	if t == nil {
		writeErr(w, http.StatusNotFound, "task not found")
		return
	}
	writeJSON(w, http.StatusOK, t)
}

type noteRequest struct {
	Author string `json:"author"`
	Text   string `json:"text"`
}

func (s *Server) addNote(w http.ResponseWriter, r *http.Request) {
	var req noteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Text) == "" {
		writeErr(w, http.StatusBadRequest, "备注内容不能为空")
		return
	}
	if req.Author == "" {
		req.Author = "anonymous"
	}

	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	t := s.store.FindTask(r.PathValue("id"))
	if t == nil {
		writeErr(w, http.StatusNotFound, "task not found")
		return
	}
	t.Notes = append(t.Notes, Note{Author: req.Author, Text: req.Text, CreatedAt: time.Now()})
	t.UpdatedAt = time.Now()
	if err := s.store.saveLocked(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) closeTask(w http.ResponseWriter, r *http.Request) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	t := s.store.FindTask(r.PathValue("id"))
	if t == nil {
		writeErr(w, http.StatusNotFound, "task not found")
		return
	}
	now := time.Now()
	t.Status = "closed"
	t.ClosedAt = &now
	t.UpdatedAt = now
	if err := s.store.saveLocked(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, t)
}

type ownerRequest struct {
	Owner string `json:"owner"`
}

// transferOwner 负责人变化时，将未完成项一并转移给新负责人。
func (s *Server) transferOwner(w http.ResponseWriter, r *http.Request) {
	var req ownerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Owner) == "" {
		writeErr(w, http.StatusBadRequest, "新负责人不能为空")
		return
	}

	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	t := s.store.FindTask(r.PathValue("id"))
	if t == nil {
		writeErr(w, http.StatusNotFound, "task not found")
		return
	}
	if t.Owner == req.Owner {
		writeJSON(w, http.StatusOK, t)
		return
	}

	pending := 0
	for _, a := range t.Actions {
		if !a.Done {
			pending++
		}
	}
	now := time.Now()
	t.Notes = append(t.Notes, Note{
		Author:    "system",
		Text:      fmt.Sprintf("负责人由 %s 变更为 %s，%d 项未完成跟进动作已转移", t.Owner, req.Owner, pending),
		CreatedAt: now,
	})
	t.Owner = req.Owner
	t.UpdatedAt = now
	if err := s.store.saveLocked(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) toggleAction(w http.ResponseWriter, r *http.Request) {
	idx, err := strconv.Atoi(r.PathValue("idx"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid action index")
		return
	}

	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	t := s.store.FindTask(r.PathValue("id"))
	if t == nil {
		writeErr(w, http.StatusNotFound, "task not found")
		return
	}
	if idx < 0 || idx >= len(t.Actions) {
		writeErr(w, http.StatusBadRequest, "action index out of range")
		return
	}
	t.Actions[idx].Done = !t.Actions[idx].Done
	t.UpdatedAt = time.Now()
	if err := s.store.saveLocked(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, t)
}

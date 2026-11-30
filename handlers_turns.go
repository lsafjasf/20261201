package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

// handlePlan runs the mock model over a question and records a pending turn.
func (s *Server) handlePlan(w http.ResponseWriter, r *http.Request) {
	sess, err := s.loadSession(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "会话不存在")
		return
	}
	var req struct {
		Question string `json:"question"`
	}
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.Question) == "" {
		writeErr(w, http.StatusBadRequest, "问题不能为空")
		return
	}
	ds, err := s.loadDataset(sess.DatasetID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "数据集丢失: "+err.Error())
		return
	}

	plan := s.model.Analyze(req.Question, ds)
	turn := &Turn{ID: newID("turn"), Question: req.Question, Plan: plan}
	sess.Turns = append(sess.Turns, turn)
	if err := s.store.save("sessions", sess.ID, sess); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, turn)
}

// handleExecute validates the (possibly user-edited) plan and runs it.
// Missing columns stop execution with an explanatory error.
func (s *Server) handleExecute(w http.ResponseWriter, r *http.Request) {
	sess, err := s.loadSession(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "会话不存在")
		return
	}
	var req struct {
		TurnID string     `json:"turnId"`
		Plan   *QueryPlan `json:"plan"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Plan == nil {
		writeErr(w, http.StatusBadRequest, "缺少查询计划")
		return
	}
	turn := findTurn(sess, req.TurnID)
	if turn == nil {
		writeErr(w, http.StatusNotFound, "对话轮次不存在")
		return
	}
	ds, err := s.loadDataset(sess.DatasetID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "数据集丢失: "+err.Error())
		return
	}

	if err := ValidateColumns(ds, req.Plan); err != nil {
		turn.Error = err.Error()
		_ = s.store.save("sessions", sess.ID, sess)
		writeErr(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	table, err := Execute(ds, req.Plan)
	if err != nil {
		turn.Error = err.Error()
		_ = s.store.save("sessions", sess.ID, sess)
		writeErr(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	turn.Confirmed = req.Plan
	turn.Result = table
	turn.Error = ""
	if err := s.store.save("sessions", sess.ID, sess); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, turn)
}

// handleSave persists a turn's result as a named, retrievable artifact.
func (s *Server) handleSave(w http.ResponseWriter, r *http.Request) {
	sess, err := s.loadSession(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "会话不存在")
		return
	}
	var req struct {
		TurnID string `json:"turnId"`
		Name   string `json:"name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体不是合法 JSON")
		return
	}
	turn := findTurn(sess, req.TurnID)
	if turn == nil || turn.Result == nil {
		writeErr(w, http.StatusNotFound, "该轮次还没有可保存的结果")
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		req.Name = turn.Question
	}
	saved := &SavedResult{
		ID: newID("res"), Name: req.Name, SessionID: sess.ID,
		Question: turn.Question, Plan: turn.Confirmed,
		Table: turn.Result, SavedAt: time.Now(),
	}
	if err := s.store.save("results", saved.ID, saved); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	turn.SavedAs = saved.ID
	_ = s.store.save("sessions", sess.ID, sess)
	writeJSON(w, http.StatusCreated, saved)
}

func (s *Server) handleListResults(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.list("results", func(id string, raw []byte) (any, error) {
		var res SavedResult
		if err := json.Unmarshal(raw, &res); err != nil {
			return nil, err
		}
		return res, nil
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleGetResult(w http.ResponseWriter, r *http.Request) {
	var res SavedResult
	if err := s.store.load("results", r.PathValue("id"), &res); err != nil {
		writeErr(w, http.StatusNotFound, "结果不存在")
		return
	}
	writeJSON(w, http.StatusOK, res)
}

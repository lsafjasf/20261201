package main

import (
	"net/http"
	"strings"
	"unicode/utf8"
)

type planRequest struct {
	Prompt  string            `json:"prompt"`
	Answers map[string]string `json:"answers"`
}

type planIDRequest struct {
	PlanID string `json:"planId"`
}

func (s *Server) handlePlan(w http.ResponseWriter, r *http.Request) {
	table, err := s.store.GetTable(r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	var request planRequest
	if err := decodeJSON(w, r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	request.Prompt = strings.TrimSpace(request.Prompt)
	if utf8.RuneCountInString(request.Prompt) > 1000 {
		writeError(w, http.StatusBadRequest, "prompt_too_long", "操作需求不能超过 1000 个字符")
		return
	}
	for key, value := range request.Answers {
		if len(key) > 64 || utf8.RuneCountInString(value) > 120 {
			writeError(w, http.StatusBadRequest, "invalid_answer", "补充字段格式无效")
			return
		}
	}

	snapshot := Snapshot{Columns: table.Columns, Rows: table.Rows}
	result := s.planner.Plan(snapshot, request.Prompt, request.Answers)
	result.BaseVersion = table.Version
	if result.Status == "ready" {
		pending, saveErr := s.store.SavePlan(
			table.ID,
			table.Version,
			result.Plan,
			request.Prompt,
		)
		if saveErr != nil {
			writeStoreError(w, saveErr)
			return
		}
		result.PlanID = pending.ID
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleApply(w http.ResponseWriter, r *http.Request) {
	var request planIDRequest
	if err := decodeJSON(w, r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	if strings.TrimSpace(request.PlanID) == "" {
		writeError(w, http.StatusBadRequest, "missing_plan", "缺少待应用的计划")
		return
	}
	table, err := s.store.ApplyPlan(r.PathValue("id"), request.PlanID)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"table": table})
}

func (s *Server) handleUndo(w http.ResponseWriter, r *http.Request) {
	table, err := s.store.Undo(r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"table": table})
}

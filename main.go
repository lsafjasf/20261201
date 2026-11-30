package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

const lowScoreThreshold = 6 // 评分 <= 6 视为低分

type Server struct {
	store *Store
}

func main() {
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	store, err := NewStore("data")
	if err != nil {
		log.Fatal(err)
	}
	srv := &Server{store: store}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/surveys", srv.createSurvey)
	mux.HandleFunc("GET /api/surveys", srv.listSurveys)
	mux.HandleFunc("GET /api/tasks", srv.listTasks)
	mux.HandleFunc("GET /api/tasks/{id}", srv.getTask)
	mux.HandleFunc("POST /api/tasks/{id}/notes", srv.addNote)
	mux.HandleFunc("POST /api/tasks/{id}/close", srv.closeTask)
	mux.HandleFunc("POST /api/tasks/{id}/owner", srv.transferOwner)
	mux.HandleFunc("POST /api/tasks/{id}/actions/{idx}", srv.toggleAction)
	mux.Handle("/", http.FileServer(http.Dir("static")))

	log.Println("listening on http://localhost" + addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

type surveyRequest struct {
	CustomerID   string `json:"customer_id"`
	CustomerName string `json:"customer_name"`
	Score        int    `json:"score"`
	Comment      string `json:"comment"`
	Owner        string `json:"owner"`
}

type surveyResponse struct {
	Survey Survey `json:"survey"`
	Task   *Task  `json:"task,omitempty"`
	Result string `json:"result"` // created / merged / reopened / none
}

func (s *Server) createSurvey(w http.ResponseWriter, r *http.Request) {
	var req surveyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if strings.TrimSpace(req.CustomerID) == "" || req.Score < 1 || req.Score > 10 {
		writeErr(w, http.StatusBadRequest, "customer_id 必填，score 需在 1-10 之间")
		return
	}
	if req.CustomerName == "" {
		req.CustomerName = req.CustomerID
	}

	survey, err := s.store.AddSurvey(Survey{
		CustomerID:   req.CustomerID,
		CustomerName: req.CustomerName,
		Score:        req.Score,
		Comment:      req.Comment,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	resp := surveyResponse{Survey: survey, Result: "none"}
	if survey.Score <= lowScoreThreshold {
		task, result, err := s.applyFollowUp(survey, req.Owner)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		resp.Task = task
		resp.Result = result
	}
	writeJSON(w, http.StatusCreated, resp)
}

// applyFollowUp 实现去重逻辑：同一客户已有未关闭任务则合并反馈；
// 已关闭则重新打开；否则新建任务。
func (s *Server) applyFollowUp(sv Survey, owner string) (*Task, string, error) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()

	ext := Extract(sv.Comment)
	now := time.Now()

	if t := s.store.FindTaskByCustomer(sv.CustomerID); t != nil {
		t.FeedbackIDs = append(t.FeedbackIDs, sv.ID)
		t.Reasons = mergeStrings(t.Reasons, ext.Reasons)
		t.Commitments = mergeStrings(t.Commitments, ext.Commitments)
		if ext.LastContact != "暂无记录" {
			t.LastContact = ext.LastContact
		}
		t.UpdatedAt = now

		if t.Status == "closed" {
			t.Status = "open"
			t.ClosedAt = nil
			t.ReopenCount++
			t.Actions = append(t.Actions, ActionItem{Text: "处理重新打开的新一轮低分反馈"})
			t.Notes = append(t.Notes, Note{Author: "system", Text: "新低分反馈，任务重新打开", CreatedAt: now})
			return t, "reopened", s.store.saveLocked()
		}
		t.Notes = append(t.Notes, Note{Author: "system", Text: "同一客户重复低分反馈，已合并到本任务（去重，不新建）", CreatedAt: now})
		return t, "merged", s.store.saveLocked()
	}

	if owner == "" {
		owner = "未分配"
	}
	actions := make([]ActionItem, 0, len(ext.Actions))
	for _, a := range ext.Actions {
		actions = append(actions, ActionItem{Text: a})
	}
	task := Task{
		ID:           s.store.nextIDLocked("task"),
		SurveyID:     sv.ID,
		CustomerID:   sv.CustomerID,
		CustomerName: sv.CustomerName,
		Status:       "open",
		Owner:        owner,
		Reasons:      ext.Reasons,
		LastContact:  ext.LastContact,
		Commitments:  ext.Commitments,
		Actions:      actions,
		FeedbackIDs:  []string{sv.ID},
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	s.store.Tasks = append(s.store.Tasks, task)
	created := s.store.Tasks[len(s.store.Tasks)-1]
	return &created, "created", s.store.saveLocked()
}

func mergeStrings(base, extra []string) []string {
	seen := map[string]bool{}
	for _, v := range base {
		seen[v] = true
	}
	out := append([]string{}, base...)
	for _, v := range extra {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

func (s *Server) listSurveys(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.ListSurveys())
}

func (s *Server) listTasks(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.ListTasks())
}

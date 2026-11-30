package main

import (
	"encoding/json"
	"flag"
	"log"
	"net/http"
	"sort"
	"strings"
)

type Server struct {
	store *Store
}

func main() {
	addr := flag.String("addr", ":8081", "listen address")
	flag.Parse()
	store, err := NewStore("data")
	if err != nil {
		log.Fatal(err)
	}
	srv := &Server{store: store}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/issues", srv.listIssues)
	mux.HandleFunc("POST /api/issues", srv.createIssue)
	mux.HandleFunc("GET /api/issues/{id}", srv.getIssue)
	mux.HandleFunc("GET /api/issues/{id}/matches", srv.issueMatches)
	mux.HandleFunc("POST /api/merges", srv.createMerge)
	mux.HandleFunc("GET /api/merges", srv.listMerges)
	mux.HandleFunc("GET /api/merges/{id}", srv.getMerge)
	mux.HandleFunc("POST /api/merges/{id}/split", srv.splitMerge)
	mux.Handle("/", http.FileServer(http.Dir("static")))

	log.Println("listening on http://localhost" + *addr)
	log.Fatal(http.ListenAndServe(*addr, mux))
}

func writeJSONResp(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSONResp(w, code, map[string]string{"error": msg})
}

func (s *Server) listIssues(w http.ResponseWriter, r *http.Request) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	out := make([]*Issue, 0, len(s.store.issues))
	for _, i := range s.store.issues {
		out = append(out, i)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].CreatedAt > out[b].CreatedAt })
	writeJSONResp(w, 200, out)
}

type createIssueReq struct {
	Customer    string       `json:"customer"`
	Product     string       `json:"product"`
	Title       string       `json:"title"`
	Message     string       `json:"message"`
	Commitments []Commitment `json:"commitments"`
}

func (s *Server) createIssue(w http.ResponseWriter, r *http.Request) {
	var req createIssueReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "invalid json")
		return
	}
	if req.Customer == "" || req.Product == "" || req.Title == "" {
		writeErr(w, 400, "customer、product、title 不能为空")
		return
	}
	s.store.mu.Lock()
	issue := &Issue{
		ID:          s.store.nextIDLocked("ISS"),
		Customer:    req.Customer,
		Product:     req.Product,
		Title:       req.Title,
		Commitments: req.Commitments,
		Status:      "open",
		CreatedAt:   now(),
	}
	if req.Message != "" {
		issue.Messages = append(issue.Messages, Message{Sender: "customer", Text: req.Message, At: now()})
	}
	s.store.issues[issue.ID] = issue
	history := make([]*Issue, 0, len(s.store.issues))
	for _, h := range s.store.issues {
		history = append(history, h)
	}
	matches := findMatches(issue, history)
	if err := s.store.saveLocked(); err != nil {
		s.store.mu.Unlock()
		writeErr(w, 500, err.Error())
		return
	}
	s.store.mu.Unlock()
	writeJSONResp(w, 201, map[string]any{"issue": issue, "matches": matches})
}

func (s *Server) getIssue(w http.ResponseWriter, r *http.Request) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	issue, ok := s.store.issues[r.PathValue("id")]
	if !ok {
		writeErr(w, 404, "issue not found")
		return
	}
	writeJSONResp(w, 200, issue)
}

func (s *Server) issueMatches(w http.ResponseWriter, r *http.Request) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	issue, ok := s.store.issues[r.PathValue("id")]
	if !ok {
		writeErr(w, 404, "issue not found")
		return
	}
	history := make([]*Issue, 0, len(s.store.issues))
	for _, h := range s.store.issues {
		history = append(history, h)
	}
	writeJSONResp(w, 200, findMatches(issue, history))
}

type createMergeReq struct {
	PrimaryID string   `json:"primaryId"`
	MergedIDs []string `json:"mergedIds"`
	Reason    string   `json:"reason"`
}

// createMerge 合并请求：保留各次原始请求，仅标记 mergedInto 关联。
func (s *Server) createMerge(w http.ResponseWriter, r *http.Request) {
	var req createMergeReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "invalid json")
		return
	}
	if req.PrimaryID == "" || len(req.MergedIDs) == 0 || strings.TrimSpace(req.Reason) == "" {
		writeErr(w, 400, "primaryId、mergedIds、reason 不能为空")
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	if _, ok := s.store.issues[req.PrimaryID]; !ok {
		writeErr(w, 404, "primary issue not found")
		return
	}
	seen := map[string]bool{req.PrimaryID: true}
	for _, id := range req.MergedIDs {
		if seen[id] {
			writeErr(w, 400, "mergedIds 不能包含主请求或重复项")
			return
		}
		seen[id] = true
		issue, ok := s.store.issues[id]
		if !ok {
			writeErr(w, 404, "issue not found: "+id)
			return
		}
		if issue.MergedInto != "" {
			writeErr(w, 409, "issue 已被合并: "+id)
			return
		}
	}
	rec := &MergeRecord{
		ID:        s.store.nextIDLocked("MRG"),
		PrimaryID: req.PrimaryID,
		MergedIDs: req.MergedIDs,
		Reason:    req.Reason,
		Active:    true,
		CreatedAt: now(),
	}
	s.store.merges[rec.ID] = rec
	for _, id := range req.MergedIDs {
		s.store.issues[id].MergedInto = rec.ID
	}
	if err := s.store.saveLocked(); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSONResp(w, 201, rec)
}

func (s *Server) listMerges(w http.ResponseWriter, r *http.Request) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	out := make([]*MergeRecord, 0, len(s.store.merges))
	for _, m := range s.store.merges {
		out = append(out, m)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].CreatedAt > out[b].CreatedAt })
	writeJSONResp(w, 200, out)
}

// getMerge 返回合并记录及每个原始请求的完整消息，供客服查看。
func (s *Server) getMerge(w http.ResponseWriter, r *http.Request) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	rec, ok := s.store.merges[r.PathValue("id")]
	if !ok {
		writeErr(w, 404, "merge record not found")
		return
	}
	ids := append([]string{rec.PrimaryID}, rec.MergedIDs...)
	originals := make([]*Issue, 0, len(ids))
	for _, id := range ids {
		if issue, ok := s.store.issues[id]; ok {
			originals = append(originals, issue)
		}
	}
	writeJSONResp(w, 200, map[string]any{"record": rec, "originals": originals})
}

// splitMerge 拆分：作废合并记录并恢复各请求的原始关联状态。
func (s *Server) splitMerge(w http.ResponseWriter, r *http.Request) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	rec, ok := s.store.merges[r.PathValue("id")]
	if !ok {
		writeErr(w, 404, "merge record not found")
		return
	}
	if !rec.Active {
		writeErr(w, 409, "该合并记录已拆分")
		return
	}
	rec.Active = false
	rec.SplitAt = now()
	for _, id := range rec.MergedIDs {
		if issue, ok := s.store.issues[id]; ok && issue.MergedInto == rec.ID {
			issue.MergedInto = ""
		}
	}
	if err := s.store.saveLocked(); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSONResp(w, 200, rec)
}

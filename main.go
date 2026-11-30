package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"
)

type Server struct {
	store *Store
	model MockModel
}

func main() {
	store, err := OpenStore("data.json")
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	srv := &Server{store: store}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/accounts", srv.handleAccounts)
	mux.HandleFunc("GET /api/accounts/{id}/context", srv.handleContext)
	mux.HandleFunc("GET /api/accounts/{id}/brief", srv.handleGetBrief)
	mux.HandleFunc("POST /api/accounts/{id}/brief/generate", srv.handleGenerate)
	mux.HandleFunc("PUT /api/accounts/{id}/brief/conclusion", srv.handleConclusion)
	mux.HandleFunc("POST /api/accounts/{id}/brief/pin", srv.handlePin)
	mux.Handle("/", http.FileServer(http.Dir("static")))
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	log.Printf("listening on http://localhost:%s", port)
	log.Fatal(http.ListenAndServe(":"+port, mux))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (s *Server) handleAccounts(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Snapshot().Accounts)
}

type contextResponse struct {
	Account       Account         `json:"account"`
	Opportunities []Opportunity   `json:"opportunities"`
	Contacts      []ContactRecord `json:"contacts"`
	Tasks         []Task          `json:"tasks"`
}

func (s *Server) accountContext(id string) (contextResponse, bool) {
	acct, ok := s.store.Account(id)
	if !ok {
		return contextResponse{}, false
	}
	st := s.store.Snapshot()
	resp := contextResponse{Account: acct}
	for _, o := range st.Opportunities {
		if o.AccountID == id {
			resp.Opportunities = append(resp.Opportunities, o)
		}
	}
	for _, c := range st.Contacts {
		if c.AccountID == id {
			resp.Contacts = append(resp.Contacts, c)
		}
	}
	for _, t := range st.Tasks {
		if t.AccountID == id {
			resp.Tasks = append(resp.Tasks, t)
		}
	}
	return resp, true
}

func (s *Server) handleContext(w http.ResponseWriter, r *http.Request) {
	resp, ok := s.accountContext(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "account not found")
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleGetBrief(w http.ResponseWriter, r *http.Request) {
	b, ok := s.store.Snapshot().Briefs[r.PathValue("id")]
	if !ok {
		writeErr(w, http.StatusNotFound, "brief not generated yet")
		return
	}
	writeJSON(w, http.StatusOK, b)
}

func (s *Server) handleGenerate(w http.ResponseWriter, r *http.Request) {
	ctx, ok := s.accountContext(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "account not found")
		return
	}
	brief := s.model.Summarize(ctx.Account, ctx.Opportunities, ctx.Contacts, ctx.Tasks)
	if old, exists := s.store.Snapshot().Briefs[ctx.Account.ID]; exists {
		if old.Edited {
			brief.Conclusion = old.Conclusion
			brief.Edited = true
		}
		pinned := map[string]bool{}
		for _, it := range old.Items {
			if it.Pinned {
				pinned[it.ID] = true
			}
		}
		for i := range brief.Items {
			if pinned[brief.Items[i].ID] {
				brief.Items[i].Pinned = true
			}
		}
	}
	if err := s.store.SaveBrief(brief); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, brief)
}

func (s *Server) handleConclusion(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Conclusion string `json:"conclusion"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Conclusion) == "" {
		writeErr(w, http.StatusBadRequest, "invalid conclusion")
		return
	}
	b, ok, err := s.store.UpdateConclusion(r.PathValue("id"), body.Conclusion)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !ok {
		writeErr(w, http.StatusNotFound, "brief not generated yet")
		return
	}
	writeJSON(w, http.StatusOK, b)
}

func (s *Server) handlePin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ItemID string `json:"itemId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.ItemID == "" {
		writeErr(w, http.StatusBadRequest, "invalid itemId")
		return
	}
	b, ok, err := s.store.TogglePin(r.PathValue("id"), body.ItemID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !ok {
		writeErr(w, http.StatusNotFound, "brief or item not found")
		return
	}
	writeJSON(w, http.StatusOK, b)
}

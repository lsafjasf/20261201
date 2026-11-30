package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"
)

type server struct {
	store *Store
	mux   *http.ServeMux
}

func main() {
	store, err := OpenStore("data")
	if err != nil {
		log.Fatal(err)
	}
	srv := &server{store: store, mux: http.NewServeMux()}
	srv.routes()
	addr := ":8080"
	if v := os.Getenv("ADDR"); v != "" {
		addr = v
	}
	log.Printf("续约计划服务已启动: http://localhost%s", addr)
	log.Fatal(http.ListenAndServe(addr, srv.mux))
}

func (s *server) routes() {
	s.mux.Handle("/", http.FileServer(http.Dir("static")))
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("POST /api/plans/generate", s.handleGenerate)
	s.mux.HandleFunc("POST /api/contracts/{id}/extend", s.handleExtend)
	s.mux.HandleFunc("POST /api/contracts/{id}/owner", s.handleOwner)
	s.mux.HandleFunc("POST /api/tasks/{id}/complete", s.handleComplete)
	s.mux.HandleFunc("POST /api/tasks/{id}/lock", s.handleLock)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, err error) {
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
}

func decodeBody(r *http.Request, v any) error {
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(v)
}

func (s *server) handleState(w http.ResponseWriter, r *http.Request) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"contracts": s.store.Contracts,
		"plans":     s.store.Plans,
		"tasks":     s.store.Tasks,
		"events":    s.store.Events,
	})
}

func (s *server) handleGenerate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ContractID string `json:"contractId"`
	}
	if err := decodeBody(r, &body); err != nil || strings.TrimSpace(body.ContractID) == "" {
		writeErr(w, err)
		return
	}
	plan, err := s.store.GeneratePlan(body.ContractID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

func (s *server) handleExtend(w http.ResponseWriter, r *http.Request) {
	var body struct {
		NewEnd string `json:"newEnd"`
	}
	if err := decodeBody(r, &body); err != nil {
		writeErr(w, err)
		return
	}
	if err := s.store.ExtendContract(r.PathValue("id"), body.NewEnd); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"ok": "true"})
}

func (s *server) handleOwner(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Owner string `json:"owner"`
	}
	if err := decodeBody(r, &body); err != nil {
		writeErr(w, err)
		return
	}
	if err := s.store.ChangeOwner(r.PathValue("id"), body.Owner); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"ok": "true"})
}

func (s *server) handleComplete(w http.ResponseWriter, r *http.Request) {
	if err := s.store.CompleteTask(r.PathValue("id")); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"ok": "true"})
}

func (s *server) handleLock(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Locked bool `json:"locked"`
	}
	if err := decodeBody(r, &body); err != nil {
		writeErr(w, err)
		return
	}
	if err := s.store.SetTaskLock(r.PathValue("id"), body.Locked); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"ok": "true"})
}

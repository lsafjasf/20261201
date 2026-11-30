package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"
)

type Server struct {
	store *Store
	model MockModel
}

func NewServer(store *Store) *Server {
	return &Server{store: store}
}

// Session is one analysis conversation over a dataset.
type Session struct {
	ID        string    `json:"id"`
	DatasetID string    `json:"datasetId"`
	CreatedAt time.Time `json:"createdAt"`
	Turns     []*Turn   `json:"turns"`
}

// Turn is one question -> plan -> confirmed execution cycle.
type Turn struct {
	ID        string        `json:"id"`
	Question  string        `json:"question"`
	Plan      *PlanResponse `json:"plan"`
	Confirmed *QueryPlan    `json:"confirmed,omitempty"`
	Result    *ResultTable  `json:"result,omitempty"`
	Error     string        `json:"error,omitempty"`
	SavedAs   string        `json:"savedAs,omitempty"`
}

// SavedResult is a persisted, named query result.
type SavedResult struct {
	ID        string       `json:"id"`
	Name      string       `json:"name"`
	SessionID string       `json:"sessionId"`
	Question  string       `json:"question"`
	Plan      *QueryPlan   `json:"plan"`
	Table     *ResultTable `json:"table"`
	SavedAt   time.Time    `json:"savedAt"`
}

func (s *Server) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/datasets", s.handleListDatasets)
	mux.HandleFunc("POST /api/datasets", s.handleUploadDataset)
	mux.HandleFunc("GET /api/datasets/{id}", s.handleGetDataset)
	mux.HandleFunc("POST /api/sessions", s.handleCreateSession)
	mux.HandleFunc("GET /api/sessions/{id}", s.handleGetSession)
	mux.HandleFunc("POST /api/sessions/{id}/plan", s.handlePlan)
	mux.HandleFunc("POST /api/sessions/{id}/execute", s.handleExecute)
	mux.HandleFunc("POST /api/sessions/{id}/save", s.handleSave)
	mux.HandleFunc("GET /api/results", s.handleListResults)
	mux.HandleFunc("GET /api/results/{id}", s.handleGetResult)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decodeJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(v)
}

func (s *Server) loadDataset(id string) (*Dataset, error) {
	var ds Dataset
	if err := s.store.load("datasets", id, &ds); err != nil {
		return nil, err
	}
	return &ds, nil
}

func (s *Server) loadSession(id string) (*Session, error) {
	var sess Session
	if err := s.store.load("sessions", id, &sess); err != nil {
		return nil, err
	}
	return &sess, nil
}

func findTurn(sess *Session, turnID string) *Turn {
	for _, t := range sess.Turns {
		if t.ID == turnID {
			return t
		}
	}
	return nil
}

func isNotFound(err error) bool { return errors.Is(err, ErrNotFound) }

// Package server exposes the clustering engine over a JSON HTTP API and
// serves the embedded single-page UI.
package server

import (
	"encoding/json"
	"io/fs"
	"net/http"

	"faqcluster/internal/cluster"
	"faqcluster/internal/model"
	"faqcluster/internal/store"
)

// Server holds the dependencies for the HTTP handlers.
type Server struct {
	engine *cluster.Engine
	store  *store.Store
	static fs.FS
}

// New builds a Server serving static assets from the given filesystem.
func New(engine *cluster.Engine, st *store.Store, static fs.FS) *Server {
	return &Server{engine: engine, store: st, static: static}
}

// Routes returns the root handler with all API and static routes registered.
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/state", s.handleState)
	mux.HandleFunc("GET /api/history", s.handleHistory)
	mux.HandleFunc("POST /api/import", s.handleImport)
	mux.HandleFunc("POST /api/groups/merge", s.handleMerge)
	mux.HandleFunc("POST /api/groups/split", s.handleSplit)
	mux.HandleFunc("POST /api/groups/rename", s.handleRename)
	mux.HandleFunc("POST /api/groups/promote", s.handlePromote)
	mux.HandleFunc("POST /api/rollback", s.handleRollback)
	mux.Handle("GET /", http.FileServerFS(s.static))
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return false
	}
	return true
}

// groupView is the API representation of a group with its questions inlined.
type groupView struct {
	*model.Group
	Count     int               `json:"count"`
	Questions []*model.Question `json:"questions"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	st := s.store.View()
	groups := make([]groupView, 0, len(st.Groups))
	for _, g := range st.Groups {
		gv := groupView{Group: g, Count: len(g.QuestionIDs)}
		for _, qid := range g.QuestionIDs {
			gv.Questions = append(gv.Questions, st.Questions[qid])
		}
		groups = append(groups, gv)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"version":   st.Version,
		"batch":     st.Batch,
		"questions": len(st.Questions),
		"groups":    groups,
		"updatedAt": st.UpdatedAt,
	})
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"current": s.store.View().Version,
		"entries": s.store.History(),
	})
}

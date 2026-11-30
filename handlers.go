package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"
)

type server struct {
	store *Store
	mux   *http.ServeMux
}

func newServer(s *Store) *server {
	srv := &server{store: s, mux: http.NewServeMux()}
	srv.mux.HandleFunc("GET /api/rulesets", srv.listRuleSets)
	srv.mux.HandleFunc("POST /api/rulesets", srv.createRuleSet)
	srv.mux.HandleFunc("PUT /api/rulesets/{id}", srv.updateRuleSet)
	srv.mux.HandleFunc("GET /api/articles", srv.listArticles)
	srv.mux.HandleFunc("POST /api/articles", srv.createArticle)
	srv.mux.HandleFunc("POST /api/articles/{id}/publish", srv.publishArticle)
	srv.mux.HandleFunc("POST /api/articles/{id}/adopt", srv.adoptFinding)
	srv.mux.HandleFunc("POST /api/check", srv.check)
	srv.mux.HandleFunc("GET /api/exceptions", srv.listExceptions)
	srv.mux.HandleFunc("POST /api/exceptions", srv.createException)
	srv.mux.HandleFunc("POST /api/exceptions/{id}/review", srv.reviewException)
	srv.mux.HandleFunc("GET /api/impact", srv.impact)
	srv.mux.Handle("GET /", http.FileServer(http.Dir("static")))
	return srv
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, err error) {
	writeJSON(w, code, map[string]string{"error": err.Error()})
}

func decode(r *http.Request, v any) error {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		return errors.New("invalid JSON body")
	}
	return nil
}

func (srv *server) listRuleSets(w http.ResponseWriter, r *http.Request) {
	srv.store.mu.RLock()
	defer srv.store.mu.RUnlock()
	writeJSON(w, 200, srv.store.RuleSets)
}

func (srv *server) createRuleSet(w http.ResponseWriter, r *http.Request) {
	var rs RuleSet
	if err := decode(r, &rs); err != nil {
		writeErr(w, 400, err)
		return
	}
	srv.store.mu.Lock()
	defer srv.store.mu.Unlock()
	rs.ID = srv.store.nextID("rs")
	rs.Version = 1
	rs.UpdatedAt = time.Now()
	srv.store.RuleSets = append(srv.store.RuleSets, rs)
	if err := srv.store.save(); err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 201, rs)
}

// updateRuleSet 更新规范并递增版本号，用于后续影响分析。
func (srv *server) updateRuleSet(w http.ResponseWriter, r *http.Request) {
	var in RuleSet
	if err := decode(r, &in); err != nil {
		writeErr(w, 400, err)
		return
	}
	srv.store.mu.Lock()
	defer srv.store.mu.Unlock()
	rs, err := srv.store.findRuleSet(r.PathValue("id"))
	if err != nil {
		writeErr(w, 404, err)
		return
	}
	in.ID = rs.ID
	in.Version = rs.Version + 1
	in.UpdatedAt = time.Now()
	*rs = in
	if err := srv.store.save(); err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, in)
}

func (srv *server) listArticles(w http.ResponseWriter, r *http.Request) {
	srv.store.mu.RLock()
	defer srv.store.mu.RUnlock()
	writeJSON(w, 200, srv.store.Articles)
}

func (srv *server) createArticle(w http.ResponseWriter, r *http.Request) {
	var a Article
	if err := decode(r, &a); err != nil {
		writeErr(w, 400, err)
		return
	}
	srv.store.mu.Lock()
	defer srv.store.mu.Unlock()
	a.ID = srv.store.nextID("art")
	a.Status = "draft"
	a.CreatedAt = time.Now()
	srv.store.Articles = append(srv.store.Articles, a)
	if err := srv.store.save(); err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 201, a)
}

func (srv *server) publishArticle(w http.ResponseWriter, r *http.Request) {
	srv.store.mu.Lock()
	defer srv.store.mu.Unlock()
	a, err := srv.store.findArticle(r.PathValue("id"))
	if err != nil {
		writeErr(w, 404, err)
		return
	}
	a.Status = "published"
	a.PublishedAt = time.Now()
	if err := srv.store.save(); err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, a)
}

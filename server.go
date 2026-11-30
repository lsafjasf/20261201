package main

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
)

type Server struct {
	store *Store
}

func NewServer(s *Store) *Server { return &Server{store: s} }

func (srv *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/project", srv.handleProject)
	mux.HandleFunc("POST /api/materials", srv.handleMerge)
	mux.HandleFunc("POST /api/items/{id}/edit", srv.handleEdit)
	mux.HandleFunc("POST /api/items/{id}/lock", srv.handleLock)
	mux.HandleFunc("POST /api/items/{id}/restore", srv.handleRestore)
	mux.HandleFunc("GET /api/items/{id}/history", srv.handleItemHistory)
	mux.HandleFunc("GET /api/versions", srv.handleVersions)
	mux.HandleFunc("GET /api/versions/{id}", srv.handleVersion)
	mux.Handle("/", http.FileServer(http.Dir("static")))
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体不是合法 JSON")
		return false
	}
	return true
}

type groupView struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Items []Item `json:"items"`
}

type projectView struct {
	Name     string        `json:"name"`
	Groups   []groupView   `json:"groups"`
	Versions []versionMeta `json:"versions"`
}

type versionMeta struct {
	ID        int    `json:"id"`
	CreatedAt string `json:"createdAt"`
	Reason    string `json:"reason"`
	Note      string `json:"note"`
}

func versionMetas(p *Project) []versionMeta {
	out := make([]versionMeta, 0, len(p.Versions))
	for _, v := range p.Versions {
		out = append(out, versionMeta{
			ID:        v.ID,
			CreatedAt: v.CreatedAt.Format("2006-01-02 15:04:05"),
			Reason:    v.Reason,
			Note:      v.Note,
		})
	}
	return out
}

func buildProjectView(p *Project) projectView {
	view := projectView{Name: p.Name, Versions: versionMetas(p)}
	for _, g := range groupOrder {
		gv := groupView{Key: g, Label: groupNames[g], Items: []Item{}}
		for _, it := range p.Items {
			if it.Group == g {
				gv.Items = append(gv.Items, it)
			}
		}
		view.Groups = append(view.Groups, gv)
	}
	return view
}

func (srv *Server) handleProject(w http.ResponseWriter, r *http.Request) {
	srv.store.mu.Lock()
	defer srv.store.mu.Unlock()
	writeJSON(w, http.StatusOK, buildProjectView(srv.store.Project))
}

func (srv *Server) handleMerge(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
		Text string `json:"text"`
	}
	if !decode(w, r, &req) {
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || strings.TrimSpace(req.Text) == "" {
		writeErr(w, http.StatusBadRequest, "资料名称与内容不能为空")
		return
	}
	srv.store.mu.Lock()
	report := srv.store.Project.mergeMaterial(req.Name, req.Text)
	srv.store.Project.snapshot("merge", "合并资料："+req.Name)
	view := buildProjectView(srv.store.Project)
	srv.store.mu.Unlock()
	if err := srv.store.Save(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"report": report, "project": view})
}

func (srv *Server) handleEdit(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Text string `json:"text"`
	}
	if !decode(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Text) == "" {
		writeErr(w, http.StatusBadRequest, "内容不能为空")
		return
	}
	srv.store.mu.Lock()
	item := srv.store.Project.findItem(r.PathValue("id"))
	if item == nil {
		srv.store.mu.Unlock()
		writeErr(w, http.StatusNotFound, "段落不存在")
		return
	}
	item.Text = strings.TrimSpace(req.Text)
	item.Locked = true // 人工修改的段落标记为锁定
	item.Variants = nil
	srv.store.Project.snapshot("edit", "人工修改 "+item.ID+"（已锁定）")
	view := buildProjectView(srv.store.Project)
	srv.store.mu.Unlock()
	if err := srv.store.Save(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (srv *Server) handleLock(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Locked bool `json:"locked"`
	}
	if !decode(w, r, &req) {
		return
	}
	srv.store.mu.Lock()
	item := srv.store.Project.findItem(r.PathValue("id"))
	if item == nil {
		srv.store.mu.Unlock()
		writeErr(w, http.StatusNotFound, "段落不存在")
		return
	}
	item.Locked = req.Locked
	note := "解锁 " + item.ID
	if req.Locked {
		note = "锁定 " + item.ID
	}
	srv.store.Project.snapshot("lock", note)
	view := buildProjectView(srv.store.Project)
	srv.store.mu.Unlock()
	if err := srv.store.Save(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (srv *Server) handleRestore(w http.ResponseWriter, r *http.Request) {
	var req struct {
		VersionID int `json:"versionId"`
	}
	if !decode(w, r, &req) {
		return
	}
	srv.store.mu.Lock()
	p := srv.store.Project
	itemID := r.PathValue("id")
	item := p.findItem(itemID)
	ver := p.findVersion(req.VersionID)
	if item == nil || ver == nil {
		srv.store.mu.Unlock()
		writeErr(w, http.StatusNotFound, "段落或版本不存在")
		return
	}
	var hist *Item
	for i := range ver.Items {
		if ver.Items[i].ID == itemID {
			hist = &ver.Items[i]
			break
		}
	}
	if hist == nil {
		srv.store.mu.Unlock()
		writeErr(w, http.StatusNotFound, "该版本中不存在此段落")
		return
	}
	item.Text = hist.Text
	item.Group = hist.Group
	item.Sources = append([]string(nil), hist.Sources...)
	item.Variants = cloneItems([]Item{*hist})[0].Variants
	item.Locked = true // 恢复属于人工操作，恢复后保持锁定
	p.snapshot("restore", "恢复 "+itemID+" 到版本 "+strconv.Itoa(ver.ID)+"（已锁定）")
	view := buildProjectView(p)
	srv.store.mu.Unlock()
	if err := srv.store.Save(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, view)
}

type historyEntry struct {
	VersionID int       `json:"versionId"`
	CreatedAt string    `json:"createdAt"`
	Reason    string    `json:"reason"`
	Text      string    `json:"text"`
	Variants  []Variant `json:"variants,omitempty"`
}

func (srv *Server) handleItemHistory(w http.ResponseWriter, r *http.Request) {
	srv.store.mu.Lock()
	defer srv.store.mu.Unlock()
	itemID := r.PathValue("id")
	out := []historyEntry{}
	for _, v := range srv.store.Project.Versions {
		for _, it := range v.Items {
			if it.ID == itemID {
				out = append(out, historyEntry{
					VersionID: v.ID,
					CreatedAt: v.CreatedAt.Format("2006-01-02 15:04:05"),
					Reason:    v.Reason,
					Text:      it.Text,
					Variants:  it.Variants,
				})
				break
			}
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (srv *Server) handleVersions(w http.ResponseWriter, r *http.Request) {
	srv.store.mu.Lock()
	defer srv.store.mu.Unlock()
	writeJSON(w, http.StatusOK, versionMetas(srv.store.Project))
}

func (srv *Server) handleVersion(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "版本号不合法")
		return
	}
	srv.store.mu.Lock()
	defer srv.store.mu.Unlock()
	ver := srv.store.Project.findVersion(id)
	if ver == nil {
		writeErr(w, http.StatusNotFound, "版本不存在")
		return
	}
	writeJSON(w, http.StatusOK, ver)
}

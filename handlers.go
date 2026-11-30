package main

import (
	"encoding/json"
	"net/http"
	"time"
)

func (s *Server) handleListDatasets(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.list("datasets", func(id string, raw []byte) (any, error) {
		var ds Dataset
		if err := json.Unmarshal(raw, &ds); err != nil {
			return nil, err
		}
		return map[string]any{
			"id": ds.ID, "name": ds.Name,
			"columns": ds.Columns, "rowCount": len(ds.Rows),
		}, nil
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleUploadDataset(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if name == "" {
		name = "未命名数据集"
	}
	ds, err := ParseDataset(newID("ds"), name, r.Body)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.save("datasets", ds.ID, ds); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"id": ds.ID, "name": ds.Name, "columns": ds.Columns, "rowCount": len(ds.Rows),
	})
}

func (s *Server) handleGetDataset(w http.ResponseWriter, r *http.Request) {
	ds, err := s.loadDataset(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "数据集不存在")
		return
	}
	preview := ds.Rows
	if len(preview) > 5 {
		preview = preview[:5]
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id": ds.ID, "name": ds.Name, "columns": ds.Columns,
		"rowCount": len(ds.Rows), "preview": preview,
	})
}

func (s *Server) handleCreateSession(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DatasetID string `json:"datasetId"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体不是合法 JSON")
		return
	}
	if _, err := s.loadDataset(req.DatasetID); err != nil {
		writeErr(w, http.StatusNotFound, "数据集不存在")
		return
	}
	sess := &Session{ID: newID("sess"), DatasetID: req.DatasetID, CreatedAt: time.Now()}
	if err := s.store.save("sessions", sess.ID, sess); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, sess)
}

func (s *Server) handleGetSession(w http.ResponseWriter, r *http.Request) {
	sess, err := s.loadSession(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "会话不存在")
		return
	}
	writeJSON(w, http.StatusOK, sess)
}

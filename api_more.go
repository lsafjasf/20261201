package main

import (
	"encoding/json"
	"net/http"
)

type pinRequest struct {
	Pinned bool `json:"pinned"`
}

func (s *Server) handlePin(w http.ResponseWriter, r *http.Request) {
	var req pinRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	for i := range s.store.Explanations {
		if s.store.Explanations[i].ID == r.PathValue("id") {
			s.store.Explanations[i].Pinned = req.Pinned
			if err := s.store.saveLocked("explanations.json", s.store.Explanations); err != nil {
				writeErr(w, http.StatusInternalServerError, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, s.store.Explanations[i])
			return
		}
	}
	writeErr(w, http.StatusNotFound, "explanation not found")
}

type editParagraphRequest struct {
	DocID       string `json:"docId"`
	ParagraphID string `json:"paragraphId"`
	Text        string `json:"text"`
}

// handleEditParagraph 模拟资料版本变化：段落内容更新、文档版本 +1，
// 旧版本生成的解释全部标记为过期（固定的解释保留但同样标记过期，且不会被重新生成覆盖）。
func (s *Server) handleEditParagraph(w http.ResponseWriter, r *http.Request) {
	var req editParagraphRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	doc, err := s.store.findDocumentLocked(req.DocID)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	_, para, err := findParagraph(doc, req.ParagraphID)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	para.Text = req.Text
	doc.Version++
	staleCount := 0
	for i := range s.store.Explanations {
		e := &s.store.Explanations[i]
		if e.DocID == doc.ID && e.DocVersion < doc.Version && !e.Stale {
			e.Stale = true
			staleCount++
		}
	}
	if err := s.store.saveLocked("documents.json", s.store.Documents); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.store.saveLocked("explanations.json", s.store.Explanations); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"docId":      doc.ID,
		"newVersion": doc.Version,
		"staleCount": staleCount,
	})
}

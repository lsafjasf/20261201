package main

import (
	"encoding/json"
	"net/http"
	"sort"
	"time"
)

type Server struct {
	store *Store
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (s *Server) handleListDocuments(w http.ResponseWriter, r *http.Request) {
	type docSummary struct {
		ID      string `json:"id"`
		Project string `json:"project"`
		Title   string `json:"title"`
		Version int    `json:"version"`
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	out := make([]docSummary, 0, len(s.store.Documents))
	for _, d := range s.store.Documents {
		out = append(out, docSummary{d.ID, d.Project, d.Title, d.Version})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleGetDocument(w http.ResponseWriter, r *http.Request) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	doc, err := s.store.findDocumentLocked(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

// handleContext 切换段落时重新计算上下文：提取当前段落术语，并汇总每个术语
// 在所有项目/章节下的解释（含来源与过期标记）。
func (s *Server) handleContext(w http.ResponseWriter, r *http.Request) {
	docID := r.URL.Query().Get("docId")
	paragraphID := r.URL.Query().Get("paragraphId")
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	doc, err := s.store.findDocumentLocked(docID)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	_, para, err := findParagraph(doc, paragraphID)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	terms := ExtractTerms(para.Text)
	byTerm := map[string][]Explanation{}
	for _, t := range terms {
		byTerm[t] = explanationsForTermLocked(s.store, t)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"docId":        docID,
		"paragraphId":  paragraphID,
		"terms":        terms,
		"explanations": byTerm,
	})
}

func explanationsForTermLocked(st *Store, term string) []Explanation {
	var out []Explanation
	for _, e := range st.Explanations {
		if e.Term == term {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out
}

type explainRequest struct {
	DocID       string `json:"docId"`
	ParagraphID string `json:"paragraphId"`
	Term        string `json:"term"`
	Regenerate  bool   `json:"regenerate"`
}

// handleExplain 为当前段落生成术语解释。已固定的解释永不覆盖；
// 重新生成只替换未固定的解释。
func (s *Server) handleExplain(w http.ResponseWriter, r *http.Request) {
	var req explainRequest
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
	ch, para, err := findParagraph(doc, req.ParagraphID)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	existingIdx := -1
	for i := range s.store.Explanations {
		e := &s.store.Explanations[i]
		if e.Term == req.Term && e.ParagraphID == req.ParagraphID {
			existingIdx = i
			break
		}
	}
	if existingIdx >= 0 {
		e := s.store.Explanations[existingIdx]
		if e.Pinned {
			// 固定过的解释不能被重新生成覆盖
			writeJSON(w, http.StatusOK, map[string]any{
				"explanation": e,
				"skipped":     true,
				"reason":      "该解释已被用户固定，重新生成不会覆盖它",
				"allForTerm":  explanationsForTermLocked(s.store, req.Term),
			})
			return
		}
		if !req.Regenerate && !e.Stale {
			writeJSON(w, http.StatusOK, map[string]any{
				"explanation": e,
				"cached":      true,
				"allForTerm":  explanationsForTermLocked(s.store, req.Term),
			})
			return
		}
		// 过期或主动重新生成：替换未固定的旧解释
		s.store.Explanations = append(s.store.Explanations[:existingIdx], s.store.Explanations[existingIdx+1:]...)
	}
	_, definition, err := MockExplain(req.Term, para.Text)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	s.store.seq++
	exp := Explanation{
		ID:            "exp-" + itoa(s.store.seq),
		Term:          req.Term,
		DocID:         doc.ID,
		Project:       doc.Project,
		DocTitle:      doc.Title,
		ChapterID:     ch.ID,
		ChapterTitle:  ch.Title,
		ParagraphID:   para.ID,
		DocVersion:    doc.Version,
		ParagraphHash: hashText(para.Text),
		Definition:    definition,
		Source:        doc.Project + " / " + doc.Title + " / " + ch.Title + " / 段落 " + para.ID,
		CreatedAt:     time.Now(),
	}
	s.store.Explanations = append(s.store.Explanations, exp)
	if err := s.store.saveLocked("explanations.json", s.store.Explanations); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"explanation": exp,
		"allForTerm":  explanationsForTermLocked(s.store, req.Term),
	})
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

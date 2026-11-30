package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"kbqa/internal/docparse"
	"kbqa/internal/store"
)

const maxUploadBytes = 10 << 20 // 10 MiB

type uploadRequest struct {
	Filename    string `json:"filename"`
	ContentType string `json:"contentType"`
	Content     string `json:"content"`
}

func (s *Server) handleListDocuments(w http.ResponseWriter, _ *http.Request) {
	docs := s.DB.ListDocuments()
	out := make([]documentSummary, 0, len(docs))
	for _, doc := range docs {
		out = append(out, summarize(doc))
	}
	writeJSON(w, http.StatusOK, map[string]any{"documents": out})
}

func (s *Server) handleGetDocument(w http.ResponseWriter, r *http.Request) {
	doc, err := s.DB.GetDocument(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "文档不存在")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"document": doc})
}

func (s *Server) handleDeleteDocument(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.DB.DeleteDocument(id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "文档不存在")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.DB.RefreshStaleCitations(); err != nil {
		logRefreshErr(err)
	}
	writeJSON(w, http.StatusOK, map[string]string{"id": id, "status": "deleted"})
}

func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	var req uploadRequest
	if err := decodeJSON(w, r, &req, maxUploadBytes); err != nil {
		writeError(w, http.StatusBadRequest, "无效的 JSON 请求: "+err.Error())
		return
	}
	req.Filename = strings.TrimSpace(req.Filename)
	if req.Filename == "" {
		writeError(w, http.StatusBadRequest, "filename 不能为空")
		return
	}
	if !docparse.IsSupported(req.Filename) {
		writeError(w, http.StatusBadRequest, "仅支持 .md、.markdown、.txt 文件")
		return
	}
	if strings.TrimSpace(req.Content) == "" {
		writeError(w, http.StatusBadRequest, "content 不能为空")
		return
	}

	paragraphs := docparse.Parse(req.Filename, req.Content)
	if len(paragraphs) == 0 {
		writeError(w, http.StatusBadRequest, "文档中没有可解析的段落")
		return
	}

	contentType := req.ContentType
	if contentType == "" {
		contentType = "text/plain"
	}
	doc, err := s.DB.UpsertDocument(req.Filename, contentType, req.Content,
		func(docID string, version int) []store.Paragraph {
			for i := range paragraphs {
				paragraphs[i].ID = fmt.Sprintf("%s_v%d_p%d", docID, version, i)
			}
			return paragraphs
		})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.DB.RefreshStaleCitations(); err != nil {
		logRefreshErr(err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"document": summarize(doc)})
}

type documentSummary struct {
	ID          string    `json:"id"`
	Filename    string    `json:"filename"`
	ContentType string    `json:"contentType"`
	Version     int       `json:"version"`
	Paragraphs  int       `json:"paragraphs"`
	UploadedAt  time.Time `json:"uploadedAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

func summarize(doc *store.Document) documentSummary {
	return documentSummary{
		ID:          doc.ID,
		Filename:    doc.Filename,
		ContentType: doc.ContentType,
		Version:     doc.Version,
		Paragraphs:  len(doc.Paragraphs),
		UploadedAt:  doc.UploadedAt,
		UpdatedAt:   doc.UpdatedAt,
	}
}

func logRefreshErr(err error) {
	fmt.Println("refresh stale citations:", err)
}

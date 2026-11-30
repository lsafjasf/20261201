// Package httpapi exposes the service over a small JSON REST API and serves
// the static single-page frontend.
package httpapi

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"inbox/internal/service"
)

// Handler holds the HTTP routes.
type Handler struct {
	svc       *service.Service
	staticDir string
	mux       *http.ServeMux
}

// New builds the router.
func New(svc *service.Service, staticDir string) http.Handler {
	h := &Handler{svc: svc, staticDir: staticDir, mux: http.NewServeMux()}

	h.mux.HandleFunc("GET /api/health", h.health)
	h.mux.HandleFunc("GET /api/documents", h.listDocuments)
	h.mux.HandleFunc("POST /api/documents", h.ingest)
	h.mux.HandleFunc("GET /api/batches", h.listBatches)
	h.mux.HandleFunc("POST /api/batches", h.createBatch)
	h.mux.HandleFunc("GET /api/batches/{id}", h.getBatch)
	h.mux.HandleFunc("POST /api/batches/{id}/run", h.runBatch)
	h.mux.HandleFunc("POST /api/batches/{id}/rollback", h.rollbackBatch)
	h.mux.Handle("GET /", http.FileServer(http.Dir(staticDir)))

	return h
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mux.ServeHTTP(w, r)
}

func (h *Handler) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) listDocuments(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.svc.ListDocuments())
}

func (h *Handler) ingest(w http.ResponseWriter, r *http.Request) {
	var req service.IngestRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	doc, err := h.svc.Ingest(req)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, doc)
}

func (h *Handler) listBatches(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.svc.ListBatches())
}

func (h *Handler) createBatch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DocumentIDs []string `json:"documentIds"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	batch, err := h.svc.CreateBatch(req.DocumentIDs)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, batch)
}

func (h *Handler) getBatch(w http.ResponseWriter, r *http.Request) {
	batch, err := h.svc.GetBatch(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, batch)
}

func (h *Handler) runBatch(w http.ResponseWriter, r *http.Request) {
	batch, err := h.svc.RunBatch(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, batch)
}

func (h *Handler) rollbackBatch(w http.ResponseWriter, r *http.Request) {
	batch, err := h.svc.RollbackBatch(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, batch)
}

func decodeJSON(r *http.Request, target any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(target); err != nil {
		return err
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		log.Printf("write response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func writeServiceError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, service.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, service.ErrInvalidInput):
		status = http.StatusBadRequest
	case errors.Is(err, service.ErrBatchClosed), errors.Is(err, service.ErrNothingToRun):
		status = http.StatusConflict
	}
	writeError(w, status, err)
}

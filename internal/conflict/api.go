package conflict

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

type API struct {
	service *Service
	logger  *slog.Logger
}

func NewHandler(service *Service, webDir string, logger *slog.Logger) http.Handler {
	api := &API{service: service, logger: logger}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/state", api.getState)
	mux.HandleFunc("POST /api/check", api.runCheck)
	mux.HandleFunc("POST /api/conflicts/{id}/actions", api.applyAction)
	mux.HandleFunc("POST /api/documents/{id}/versions", api.updateDocument)
	mux.HandleFunc("GET /api/health", api.health)
	mux.Handle("/", http.FileServer(http.Dir(webDir)))
	return api.withLogging(mux)
}

func (a *API) getState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.service.Snapshot())
}

func (a *API) runCheck(w http.ResponseWriter, r *http.Request) {
	result, err := a.service.Check()
	if err != nil {
		a.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (a *API) applyAction(w http.ResponseWriter, r *http.Request) {
	var request ActionRequest
	if err := decodeJSON(w, r, &request); err != nil {
		a.writeError(w, err)
		return
	}
	conflict, err := a.service.Action(r.PathValue("id"), request)
	if err != nil {
		a.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, conflict)
}

func (a *API) updateDocument(w http.ResponseWriter, r *http.Request) {
	var request DocumentUpdateRequest
	if err := decodeJSON(w, r, &request); err != nil {
		a.writeError(w, err)
		return
	}
	result, err := a.service.UpdateDocument(r.PathValue("id"), request)
	if err != nil {
		a.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (a *API) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "time": nowRFC3339(time.Now())})
}

func (a *API) writeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	code := "internal_error"
	switch {
	case errors.Is(err, ErrNotFound):
		status, code = http.StatusNotFound, "not_found"
	case errors.Is(err, ErrInvalidAction), errors.Is(err, ErrInvalidInput):
		status, code = http.StatusBadRequest, "invalid_request"
	}
	if status >= 500 {
		a.logger.Error("request failed", "error", err)
	}
	writeJSON(w, status, map[string]any{
		"error": map[string]string{"code": code, "message": err.Error()},
	})
}

func (a *API) withLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		next.ServeHTTP(w, r)
		if strings.HasPrefix(r.URL.Path, "/api/") {
			a.logger.Info("api request", "method", r.Method, "path", r.URL.Path, "duration", time.Since(started).String())
		}
	})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return errors.New("request body is required")
		}
		return errors.Join(ErrInvalidInput, err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

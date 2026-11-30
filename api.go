package main

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
)

type API struct {
	service *Service
}

func NewAPI(service *Service) *API {
	return &API{service: service}
}

func (a *API) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/state", a.handleState)
	mux.HandleFunc("POST /api/tickets/{ticketID}/fields", a.handleSaveFields)
	mux.HandleFunc("POST /api/tickets/{ticketID}/conflicts/{conflictID}/resolve", a.handleResolveConflict)
	mux.HandleFunc("POST /api/tickets/{ticketID}/versions/{versionID}/activate", a.handleActivateVersion)
	mux.HandleFunc("POST /api/tickets/{ticketID}/generate", a.handleGenerate)
	mux.HandleFunc("POST /api/tickets/{ticketID}/snapshots", a.handleAcceptSnapshot)
	mux.HandleFunc("POST /api/tickets/{ticketID}/snapshots/{snapshotID}/send", a.handleSendSnapshot)
	mux.HandleFunc("GET /api/health", a.handleHealth)
	return a.middleware(mux)
}

func (a *API) DefaultTicketID() string {
	data := a.service.store.Read()
	if len(data.Tickets) == 0 {
		return ""
	}
	return data.Tickets[0].ID
}

func (a *API) handleState(w http.ResponseWriter, r *http.Request) {
	ticketID := strings.TrimSpace(r.URL.Query().Get("ticket"))
	if ticketID == "" {
		ticketID = a.DefaultTicketID()
	}
	state, err := a.service.TicketState(ticketID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, state)
}

func (a *API) handleSaveFields(w http.ResponseWriter, r *http.Request) {
	var req SaveFieldsRequest
	if err := readJSON(w, r, &req); err != nil {
		return
	}
	if err := a.service.SaveFields(r.PathValue("ticketID"), req); err != nil {
		writeError(w, err)
		return
	}
	a.writeState(w, r.PathValue("ticketID"))
}

func (a *API) handleResolveConflict(w http.ResponseWriter, r *http.Request) {
	var req ResolveConflictRequest
	if err := readJSON(w, r, &req); err != nil {
		return
	}
	if err := a.service.ResolveConflict(r.PathValue("ticketID"), r.PathValue("conflictID"), req); err != nil {
		writeError(w, err)
		return
	}
	a.writeState(w, r.PathValue("ticketID"))
}

func (a *API) handleActivateVersion(w http.ResponseWriter, r *http.Request) {
	var req ActivateVersionRequest
	if err := readJSON(w, r, &req); err != nil {
		return
	}
	versionID := r.PathValue("versionID")
	if err := a.service.ActivateVersion(r.PathValue("ticketID"), versionID, req); err != nil {
		writeError(w, err)
		return
	}
	a.writeState(w, r.PathValue("ticketID"))
}

func (a *API) handleGenerate(w http.ResponseWriter, r *http.Request) {
	var req GenerateRequest
	if err := readJSON(w, r, &req); err != nil {
		return
	}
	if err := a.service.Generate(r.PathValue("ticketID"), req); err != nil {
		writeError(w, err)
		return
	}
	a.writeState(w, r.PathValue("ticketID"))
}

func (a *API) handleAcceptSnapshot(w http.ResponseWriter, r *http.Request) {
	var req AcceptSnapshotRequest
	if err := readJSON(w, r, &req); err != nil {
		return
	}
	ticketID := r.PathValue("ticketID")
	snapshot, err := a.service.AcceptSnapshot(ticketID, req)
	if err != nil {
		writeError(w, err)
		return
	}
	state, err := a.service.TicketState(ticketID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 201, map[string]any{"state": state, "snapshot": snapshot})
}

func (a *API) handleSendSnapshot(w http.ResponseWriter, r *http.Request) {
	var req SendSnapshotRequest
	if err := readJSON(w, r, &req); err != nil {
		return
	}
	if req.IdempotencyKey == "" {
		req.IdempotencyKey = r.Header.Get("Idempotency-Key")
	}
	ticketID := r.PathValue("ticketID")
	result, err := a.service.SendSnapshot(ticketID, r.PathValue("snapshotID"), req)
	if err != nil {
		writeError(w, err)
		return
	}
	if r.URL.Query().Get("simulate") == "lost-response" {
		log.Printf("simulated response loss after committing snapshot %s", r.PathValue("snapshotID"))
		writeJSON(w, http.StatusBadGateway, map[string]any{
			"error": map[string]string{
				"code":    "simulated_response_lost",
				"message": "模拟网络中断：服务端已提交，客户端未收到发送结果",
			},
		})
		return
	}
	state, err := a.service.TicketState(ticketID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"state": state, "result": result})
}

func (a *API) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"ok": true, "service": "ticket-copilot"})
}

func (a *API) writeState(w http.ResponseWriter, ticketID string) {
	state, err := a.service.TicketState(ticketID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"state": state})
}

func (a *API) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				log.Printf("panic serving %s %s: %v", r.Method, r.URL.Path, recovered)
				writeJSON(w, 500, map[string]any{
					"error": map[string]string{"code": "internal_error", "message": "服务暂时不可用"},
				})
			}
		}()
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

func readJSON(w http.ResponseWriter, r *http.Request, target any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeJSON(w, 400, map[string]any{
			"error": map[string]string{"code": "invalid_json", "message": "请求 JSON 格式不正确"},
		})
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		writeJSON(w, 400, map[string]any{
			"error": map[string]string{"code": "invalid_json", "message": "请求只能包含一个 JSON 对象"},
		})
		return err
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		log.Printf("encode response: %v", err)
	}
}

func writeError(w http.ResponseWriter, err error) {
	appErr := asAppError(err)
	if appErr.Status >= 500 {
		log.Printf("request failed: %v", err)
	}
	writeJSON(w, appErr.Status, map[string]any{
		"error": map[string]string{"code": appErr.Code, "message": appErr.Message},
	})
}

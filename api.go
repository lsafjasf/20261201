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
	store *Store
}

func NewAPI(store *Store) http.Handler {
	api := &API{store: store}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", api.health)
	mux.HandleFunc("GET /api/orders", api.listOrders)
	mux.HandleFunc("GET /api/orders/{id}", api.orderDetail)
	mux.HandleFunc("POST /api/orders/{id}/evidence", api.addEvidence)
	mux.HandleFunc("POST /api/orders/{id}/reviews", api.reReview)
	mux.HandleFunc("POST /api/orders/{id}/decisions", api.decide)
	return mux
}

func (a *API) health(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]string{"status": "ok"})
}

func (a *API) listOrders(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]any{"orders": a.store.ListOrders()})
}

func (a *API) orderDetail(writer http.ResponseWriter, request *http.Request) {
	detail, err := a.store.Detail(request.PathValue("id"))
	if err != nil {
		writeStoreError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, detail)
}

func (a *API) addEvidence(writer http.ResponseWriter, request *http.Request) {
	var input AddEvidenceInput
	if err := decodeJSON(writer, request, &input); err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := a.store.AddEvidence(request.PathValue("id"), input); err != nil {
		writeStoreError(writer, err)
		return
	}
	detail, err := a.store.Detail(request.PathValue("id"))
	if err != nil {
		writeStoreError(writer, err)
		return
	}
	writeJSON(writer, http.StatusCreated, detail)
}

func (a *API) reReview(writer http.ResponseWriter, request *http.Request) {
	var input ReReviewInput
	if err := decodeJSON(writer, request, &input); err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	review, err := a.store.ReReview(request.PathValue("id"), input)
	if err != nil {
		writeStoreError(writer, err)
		return
	}
	detail, err := a.store.Detail(request.PathValue("id"))
	if err != nil {
		writeStoreError(writer, err)
		return
	}
	writeJSON(writer, http.StatusCreated, map[string]any{
		"review": review,
		"detail": detail,
	})
}

func (a *API) decide(writer http.ResponseWriter, request *http.Request) {
	var input DecisionInput
	if err := decodeJSON(writer, request, &input); err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	review, err := a.store.Decide(request.PathValue("id"), input)
	if err != nil {
		writeStoreError(writer, err)
		return
	}
	detail, err := a.store.Detail(request.PathValue("id"))
	if err != nil {
		writeStoreError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{
		"review": review,
		"detail": detail,
	})
}

func decodeJSON(writer http.ResponseWriter, request *http.Request, target any) error {
	defer request.Body.Close()
	decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		if errors.Is(err, io.EOF) {
			return errors.New("请求内容不能为空")
		}
		return errors.New("JSON 请求格式不正确")
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("请求只能包含一个 JSON 对象")
	}
	return nil
}

func writeStoreError(writer http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		writeError(writer, http.StatusNotFound, err.Error())
	case errors.Is(err, ErrInvalid):
		writeError(writer, http.StatusBadRequest, err.Error())
	case errors.Is(err, ErrConflict):
		writeError(writer, http.StatusConflict, err.Error())
	default:
		log.Printf("internal error: %v", err)
		writeError(writer, http.StatusInternalServerError, "服务器处理失败")
	}
}

func writeError(writer http.ResponseWriter, status int, message string) {
	writeJSON(writer, status, map[string]string{"error": strings.TrimSpace(message)})
}

func writeJSON(writer http.ResponseWriter, status int, value any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	if err := json.NewEncoder(writer).Encode(value); err != nil {
		log.Printf("write response: %v", err)
	}
}

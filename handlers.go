package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

type API struct {
	app *App
}

func (api *API) bootstrap(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, api.app.bootstrap())
}

func (api *API) analyze(w http.ResponseWriter, r *http.Request) {
	var request AnalyzeRequest
	if err := decodeJSON(r, &request); err != nil {
		writeAPIError(w, &appError{Status: 400, Message: "请求格式无效"})
		return
	}
	tone := strings.TrimSpace(request.Tone)
	if tone == "" {
		tone = "professional"
	}
	response, err := api.app.analyze(r.PathValue("id"), tone)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (api *API) apply(w http.ResponseWriter, r *http.Request) {
	var request ApplyRequest
	if err := decodeJSON(r, &request); err != nil {
		writeAPIError(w, &appError{Status: 400, Message: "请求格式无效"})
		return
	}
	document, err := api.app.apply(r.PathValue("id"), request)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"document": document,
		"message":  "已生成新版本，未选中的句子保持原样",
	})
}

func (api *API) checkout(w http.ResponseWriter, r *http.Request) {
	var request CheckoutRequest
	if err := decodeJSON(r, &request); err != nil {
		writeAPIError(w, &appError{Status: 400, Message: "请求格式无效"})
		return
	}
	document, err := api.app.checkout(r.PathValue("id"), request)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"document": document,
		"message":  "已回到所选版本，后续改写将从此版本分支",
	})
}

func (api *API) updateSource(w http.ResponseWriter, r *http.Request) {
	var request SourceRequest
	if err := decodeJSON(r, &request); err != nil {
		writeAPIError(w, &appError{Status: 400, Message: "请求格式无效"})
		return
	}
	document, err := api.app.updateSource(r.PathValue("id"), request)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"document": document,
		"message":  "原文已更新，并创建了新分支",
	})
}

func decodeJSON(r *http.Request, target any) error {
	defer r.Body.Close()
	decoder := json.NewDecoder(io.LimitReader(r.Body, 2<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeAPIError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	message := "服务暂时不可用"
	var typed *appError
	if errors.As(err, &typed) {
		status = typed.Status
		message = typed.Message
	}
	writeJSON(w, status, APIError{Error: message})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Frame-Options", "DENY")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

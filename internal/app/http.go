package app

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"strconv"
	"time"
)

func NewHandler(service *Service, webFiles fs.FS) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/bootstrap", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, service.Bootstrap())
	})
	mux.HandleFunc("GET /api/tables/{tableID}", func(w http.ResponseWriter, r *http.Request) {
		table, err := service.Table(r.PathValue("tableID"))
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, table)
	})
	mux.HandleFunc("GET /api/tables/{tableID}/source", func(w http.ResponseWriter, r *http.Request) {
		row, err := queryInt(r, "row")
		if err != nil {
			writeError(w, err)
			return
		}
		col, err := queryInt(r, "col")
		if err != nil {
			writeError(w, err)
			return
		}
		lookup, err := service.Source(r.PathValue("tableID"), row, col)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, lookup)
	})
	mux.HandleFunc("PUT /api/tables/{tableID}/cells/{row}/{col}", func(w http.ResponseWriter, r *http.Request) {
		row, err := strconv.Atoi(r.PathValue("row"))
		if err != nil || row < 0 {
			writeError(w, ErrInvalid)
			return
		}
		col, err := strconv.Atoi(r.PathValue("col"))
		if err != nil || col < 0 {
			writeError(w, ErrInvalid)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		var input CorrectionInput
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&input); err != nil {
			writeError(w, ErrInvalid)
			return
		}
		result, err := service.UpdateCell(r.PathValue("tableID"), row, col, input)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, result)
	})
	mux.HandleFunc("POST /api/tables/{tableID}/reparse", func(w http.ResponseWriter, r *http.Request) {
		result, err := service.ReparseTable(r.PathValue("tableID"))
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, result)
	})
	mux.Handle("GET /", http.FileServerFS(webFiles))
	return logRequests(mux)
}

func queryInt(r *http.Request, name string) (int, error) {
	raw := r.URL.Query().Get(name)
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 {
		return 0, ErrInvalid
	}
	return value, nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("write response: %v", err)
	}
}

func writeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	message := "internal server error"
	switch {
	case errors.Is(err, ErrInvalid):
		status = http.StatusBadRequest
		message = "请求参数无效"
	case errors.Is(err, ErrNotFound):
		status = http.StatusNotFound
		message = "未找到对应表格或单元格"
	}
	writeJSON(w, status, map[string]string{"error": message})
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		if len(r.URL.Path) >= 4 && r.URL.Path[:4] == "/api" {
			log.Printf("%s %s %s", r.Method, r.URL.RequestURI(), time.Since(start).Round(time.Millisecond))
		}
	})
}

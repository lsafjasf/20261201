package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type API struct {
	store *Store
}

func NewAPI(store *Store) http.Handler {
	api := &API{store: store}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", api.handleHealth)
	mux.HandleFunc("GET /api/dashboard", api.handleDashboard)
	mux.HandleFunc("GET /api/topics/{id}", api.handleTopicDetail)
	mux.HandleFunc("PATCH /api/topics/{id}", api.handleUpdateTopic)
	mux.HandleFunc("POST /api/topics/merge", api.handleMergeTopics)
	mux.HandleFunc("POST /api/topics/{id}/notes", api.handleAddNote)
	mux.HandleFunc("POST /api/imports", api.handleImport)
	mux.HandleFunc("GET /api/import-template", api.handleTemplate)
	return logRequests(mux)
}

func (a *API) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (a *API) handleDashboard(w http.ResponseWriter, r *http.Request) {
	from, to, err := parseDateRange(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, a.store.Dashboard(from, to))
}

func (a *API) handleTopicDetail(w http.ResponseWriter, r *http.Request) {
	from, to, err := parseDateRange(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	topic, ok := a.store.TopicDetail(r.PathValue("id"), from, to)
	if !ok {
		writeError(w, http.StatusNotFound, "主题不存在")
		return
	}
	writeJSON(w, http.StatusOK, TopicDetailResponse{Topic: topic})
}

func (a *API) handleImport(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	var request ImportRequest
	contentType := r.Header.Get("Content-Type")
	if strings.HasPrefix(contentType, "multipart/form-data") {
		file, header, err := r.FormFile("file")
		if err != nil {
			writeError(w, http.StatusBadRequest, "请选择要导入的文件")
			return
		}
		defer file.Close()
		raw, err := io.ReadAll(file)
		if err != nil {
			writeError(w, http.StatusBadRequest, "读取上传文件失败")
			return
		}
		request = ImportRequest{FileName: header.Filename, Content: string(raw), Format: r.FormValue("format")}
	} else {
		if err := decodeJSON(r, &request); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	records, err := parseImports(request.Content, request.Format, time.Now())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	result, err := a.store.ImportComplaints(records, request.FileName)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

func (a *API) handleUpdateTopic(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Name     string `json:"name"`
		Category string `json:"category"`
	}
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	topic, err := a.store.UpdateTopic(r.PathValue("id"), request.Name, request.Category)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, TopicDetailResponse{Topic: topic})
}

func (a *API) handleMergeTopics(w http.ResponseWriter, r *http.Request) {
	var request struct {
		TopicIDs []string `json:"topic_ids"`
		Name     string   `json:"name"`
	}
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	topic, err := a.store.MergeTopics(request.TopicIDs, request.Name)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, TopicDetailResponse{Topic: topic})
}

func (a *API) handleAddNote(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Content string `json:"content"`
		Author  string `json:"author"`
	}
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	note, err := a.store.AddNote(r.PathValue("id"), request.Content, request.Author)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"note": note})
}

func (a *API) handleTemplate(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="complaint-import-template.csv"`)
	_, _ = w.Write([]byte("\ufeff" + csvTemplate()))
}

func parseDateRange(r *http.Request) (time.Time, time.Time, error) {
	now := time.Now()
	to := endOfDay(now)
	if rawTo := r.URL.Query().Get("to"); rawTo != "" {
		parsed, err := time.ParseInLocation("2006-01-02", rawTo, time.Local)
		if err != nil {
			return time.Time{}, time.Time{}, errors.New("结束日期格式应为 YYYY-MM-DD")
		}
		to = endOfDay(parsed)
	}
	preset := r.URL.Query().Get("range")
	from := startOfDay(time.Time{})
	switch preset {
	case "", "30d":
		from = startOfDay(to.AddDate(0, 0, -29))
	case "7d":
		from = startOfDay(to.AddDate(0, 0, -6))
	case "90d":
		from = startOfDay(to.AddDate(0, 0, -89))
	case "custom":
		from = startOfDay(to.AddDate(0, 0, -29))
	default:
		return time.Time{}, time.Time{}, errors.New("无效的时间范围")
	}
	if rawFrom := r.URL.Query().Get("from"); rawFrom != "" {
		parsed, err := time.ParseInLocation("2006-01-02", rawFrom, time.Local)
		if err != nil {
			return time.Time{}, time.Time{}, errors.New("开始日期格式应为 YYYY-MM-DD")
		}
		from = startOfDay(parsed)
	}
	if from.After(to) {
		return time.Time{}, time.Time{}, errors.New("开始日期不能晚于结束日期")
	}
	if to.Sub(from) > 366*24*time.Hour {
		return time.Time{}, time.Time{}, errors.New("时间范围不能超过一年")
	}
	return from, to, nil
}

func startOfDay(value time.Time) time.Time {
	year, month, day := value.In(time.Local).Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.Local)
}

func endOfDay(value time.Time) time.Time {
	return startOfDay(value).AddDate(0, 0, 1).Add(-time.Nanosecond)
}

func decodeJSON(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, 2<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("请求格式错误: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("请求中包含多余内容")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(recorder, r)
		if strings.HasPrefix(r.URL.Path, "/api/") {
			fmt.Printf("%s %s %d %s\n", r.Method, r.URL.RequestURI(), recorder.status, time.Since(started).Round(time.Millisecond))
		}
	})
}

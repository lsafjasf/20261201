package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

func newAPIHandler(store *Store, static http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/bootstrap", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, store.Bootstrap())
	})
	mux.HandleFunc("POST /api/match", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Message string `json:"message"`
		}
		if err := decodeJSON(w, r, &input); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if strings.TrimSpace(input.Message) == "" {
			writeError(w, http.StatusBadRequest, "请输入客户异议内容")
			return
		}
		writeJSON(w, http.StatusOK, store.Match(input.Message))
	})
	mux.HandleFunc("POST /api/mock/analyze", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Message string `json:"message"`
		}
		if err := decodeJSON(w, r, &input); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if strings.TrimSpace(input.Message) == "" {
			writeError(w, http.StatusBadRequest, "请输入客户异议内容")
			return
		}
		result := store.Match(input.Message)
		writeJSON(w, http.StatusOK, result.Model)
	})
	mux.HandleFunc("GET /api/adoptions", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, store.Bootstrap().Adoptions)
	})
	mux.HandleFunc("POST /api/adoptions", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			KnowledgeID     string `json:"knowledge_id"`
			CustomerMessage string `json:"customer_message"`
			AdoptedBy       string `json:"adopted_by"`
		}
		if err := decodeJSON(w, r, &input); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		adoption, err := store.Adopt(input.KnowledgeID, input.CustomerMessage, input.AdoptedBy)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, adoption)
	})
	mux.HandleFunc("POST /api/adoptions/{id}/review", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Note string `json:"note"`
		}
		if err := decodeJSON(w, r, &input); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		adoption, err := store.ReviewAdoption(r.PathValue("id"), input.Note)
		if err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, adoption)
	})
	mux.HandleFunc("GET /api/candidates", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, store.Bootstrap().Candidates)
	})
	mux.HandleFunc("POST /api/candidates", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			QuestionID  string `json:"question_id"`
			KnowledgeID string `json:"knowledge_id"`
			Content     string `json:"content"`
			Note        string `json:"note"`
			SubmittedBy string `json:"submitted_by"`
		}
		if err := decodeJSON(w, r, &input); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		candidate, err := store.SubmitCandidate(CandidateInput{
			QuestionID:  input.QuestionID,
			KnowledgeID: input.KnowledgeID,
			Content:     input.Content,
			Note:        input.Note,
			SubmittedBy: input.SubmittedBy,
		})
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, candidate)
	})
	mux.HandleFunc("POST /api/knowledge/{questionID}/publish", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Content string `json:"content"`
			Summary string `json:"summary"`
			Owner   string `json:"owner"`
		}
		if err := decodeJSON(w, r, &input); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		result, err := store.Publish(PublishInput{
			QuestionID: r.PathValue("questionID"),
			Content:    input.Content,
			Summary:    input.Summary,
			Owner:      input.Owner,
		})
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, result)
	})
	mux.Handle("/", static)
	return commonHeaders(mux)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		if errors.Is(err, io.EOF) {
			return errors.New("请求内容不能为空")
		}
		return errors.New("请求格式不正确")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func commonHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'")
		next.ServeHTTP(w, r)
	})
}

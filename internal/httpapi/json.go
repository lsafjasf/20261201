package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"contentreview/internal/contentreview"
)

func decodeJSON(request *http.Request, target any) error {
	if request.Body == nil {
		return &contentreview.ServiceError{Code: "body_required", Message: "请求体不能为空"}
	}
	decoder := json.NewDecoder(io.LimitReader(request.Body, 2<<20))
	if err := decoder.Decode(target); err != nil {
		if errors.Is(err, io.EOF) {
			return &contentreview.ServiceError{Code: "body_required", Message: "请求体不能为空"}
		}
		return &contentreview.ServiceError{Code: "invalid_json", Message: "请求体不是有效 JSON"}
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return &contentreview.ServiceError{Code: "invalid_json", Message: "请求体只能包含一个 JSON 对象"}
	}
	return nil
}

func writeJSON(writer http.ResponseWriter, status int, value any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	encoder := json.NewEncoder(writer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return
	}
}

func writeError(writer http.ResponseWriter, status int, code, message string) {
	writeJSON(writer, status, map[string]any{
		"error": map[string]string{
			"code":    code,
			"message": message,
		},
	})
}

func (s *Server) writeServiceError(writer http.ResponseWriter, err error) {
	var serviceErr *contentreview.ServiceError
	if errors.As(err, &serviceErr) {
		status := http.StatusBadRequest
		switch serviceErr.Code {
		case "article_not_found", "finding_not_found":
			status = http.StatusNotFound
		case "finding_resolved", "finding_not_ignored":
			status = http.StatusConflict
		case "reason_required", "reason_too_long":
			status = http.StatusUnprocessableEntity
		}
		writeError(writer, status, serviceErr.Code, serviceErr.Message)
		return
	}
	var catalogErr *contentreview.CatalogError
	if errors.As(err, &catalogErr) {
		writeError(writer, http.StatusBadRequest, "rule_version_unavailable", catalogErr.Error())
		return
	}
	s.logger.Error("service error", "error", fmt.Sprintf("%v", err))
	writeError(writer, http.StatusInternalServerError, "internal_error", "服务暂时不可用")
}

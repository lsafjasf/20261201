package server

import (
	"fmt"
	"net/http"
	"strings"

	"callnotes/internal/domain"
	"callnotes/internal/mockmodel"
)

type updateFieldRequest struct {
	Value string `json:"value"`
}

func (s *Server) updateField(w http.ResponseWriter, r *http.Request) {
	var request updateFieldRequest
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	request.Value = strings.TrimSpace(request.Value)
	if request.Value == "" {
		writeError(w, http.StatusBadRequest, "字段内容不能为空")
		return
	}
	if runeLen(request.Value) > 500 {
		writeError(w, http.StatusBadRequest, "字段内容不能超过 500 个字符")
		return
	}
	key := domain.FieldKey(r.PathValue("key"))
	call, err := s.store.Update(r.PathValue("id"), func(call *domain.Call) error {
		index := fieldIndex(*call, key)
		if index < 0 {
			return fmt.Errorf("未知字段: %s", key)
		}
		field := &call.Fields[index]
		if field.Value == request.Value {
			return nil
		}
		field.Value = request.Value
		field.Source = domain.SourceManual
		field.Revision++
		field.UpdatedAt = domain.Now()
		field.UpdatedBy = "当前用户"
		call.Audit = append(call.Audit, domain.AuditEntry{
			ID: nextAuditID(*call), At: field.UpdatedAt, Type: "edit", FieldKey: key,
			Message: fmt.Sprintf("人工修正「%s」，来源标记为人工", field.Label),
			Version: call.CurrentVersion,
		})
		return nil
	})
	if err != nil {
		if strings.HasPrefix(err.Error(), "未知字段") {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, call)
}

type lockRequest struct {
	Locked bool `json:"locked"`
}

func (s *Server) setLock(w http.ResponseWriter, r *http.Request) {
	var request lockRequest
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	key := domain.FieldKey(r.PathValue("key"))
	call, err := s.store.Update(r.PathValue("id"), func(call *domain.Call) error {
		index := fieldIndex(*call, key)
		if index < 0 {
			return fmt.Errorf("未知字段: %s", key)
		}
		field := &call.Fields[index]
		if field.Locked == request.Locked {
			return nil
		}
		field.Locked = request.Locked
		field.UpdatedAt = domain.Now()
		field.UpdatedBy = "当前用户"
		action := "解锁"
		if request.Locked {
			action = "锁定"
		}
		call.Audit = append(call.Audit, domain.AuditEntry{
			ID: nextAuditID(*call), At: field.UpdatedAt, Type: "lock", FieldKey: key,
			Message: fmt.Sprintf("%s「%s」%s", action, field.Label, lockSuffix(request.Locked)),
			Version: call.CurrentVersion,
		})
		return nil
	})
	if err != nil {
		if strings.HasPrefix(err.Error(), "未知字段") {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, call)
}

type newVersionRequest struct {
	Filename string `json:"filename"`
	Text     string `json:"text"`
}

type newVersionResponse struct {
	Call          domain.Call `json:"call"`
	Updated       int         `json:"updated"`
	Preserved     int         `json:"preserved"`
	UpdatedFields []string    `json:"updatedFields"`
}

func (s *Server) addVersion(w http.ResponseWriter, r *http.Request) {
	var request newVersionRequest
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	segments, err := mockmodel.ParseTranscript(request.Filename, request.Text)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	filename := strings.TrimSpace(request.Filename)
	if filename == "" {
		filename = "通话转写-新版.txt"
	}
	updatedFields := make([]string, 0)
	preserved := 0
	call, err := s.store.Update(r.PathValue("id"), func(call *domain.Call) error {
		nextVersion := call.CurrentVersion + 1
		extracted := extractionMap(mockmodel.Extract(segments, nextVersion))
		now := domain.Now()
		for index := range call.Fields {
			field := &call.Fields[index]
			if field.Locked {
				preserved++
				continue
			}
			candidate := extracted[field.Key]
			field.Value = candidate.Value
			field.Source = domain.SourceModel
			field.Confidence = candidate.Confidence
			field.Evidence = candidate.Evidence
			field.Revision++
			field.UpdatedAt = now
			field.UpdatedBy = "mock-extractor"
			updatedFields = append(updatedFields, field.Label)
		}
		call.CurrentVersion = nextVersion
		call.Versions = append(call.Versions, domain.TranscriptVersion{
			Number: nextVersion, Filename: filename, UploadedAt: now, Segments: segments,
		})
		message := fmt.Sprintf("上传 v%d 转写，更新 %d 个未锁定字段，保留 %d 个锁定字段",
			nextVersion, len(updatedFields), preserved)
		call.Audit = append(call.Audit, domain.AuditEntry{
			ID: nextAuditID(*call), At: now, Type: "version", Message: message, Version: nextVersion,
		})
		return nil
	})
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, newVersionResponse{
		Call: call, Updated: len(updatedFields), Preserved: preserved, UpdatedFields: updatedFields,
	})
}

func fieldIndex(call domain.Call, key domain.FieldKey) int {
	for index := range call.Fields {
		if call.Fields[index].Key == key {
			return index
		}
	}
	return -1
}

func nextAuditID(call domain.Call) int {
	maximum := 0
	for _, entry := range call.Audit {
		if entry.ID > maximum {
			maximum = entry.ID
		}
	}
	return maximum + 1
}

func lockSuffix(locked bool) string {
	if locked {
		return "，后续转写更新将跳过该字段"
	}
	return "，后续转写更新会重新提取"
}

func extractionMap(fields []domain.Field) map[domain.FieldKey]domain.Field {
	result := make(map[domain.FieldKey]domain.Field, len(fields))
	for _, field := range fields {
		result[field.Key] = field
	}
	return result
}

package api

import (
	"errors"
	"net/http"
	"strings"

	"churnlens/internal/classifier"
	"churnlens/internal/domain"
	"churnlens/internal/store"
)

type reanalyzeRequest struct {
	Strategy     string `json:"strategy"`
	RuleVersion  string `json:"ruleVersion"`
	ModelVersion string `json:"modelVersion"`
	Note         string `json:"note"`
	Actor        string `json:"actor"`
}

func (s *Server) handleReanalyze(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("id")
	if _, ok := s.store.User(userID); !ok {
		writeError(w, http.StatusNotFound, "用户不存在")
		return
	}
	var request reanalyzeRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	cfg, err := classifier.NormalizeConfig(domain.EngineConfig{
		Strategy: request.Strategy, RuleVersion: request.RuleVersion, ModelVersion: request.ModelVersion,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	version, changed, err := s.store.AnalyzeAndAppend(userID, cfg, request.Note, request.Actor)
	if errors.Is(err, store.ErrNoChange) {
		s.writeActionResponse(w, userID, false, "结论与当前版本一致，未生成新版本", version)
		return
	}
	if err != nil {
		writeStoreError(w, err)
		return
	}
	s.writeActionResponse(w, userID, changed, "已生成不可变版本 v"+itoa(version.Version), version)
}

func (s *Server) handleAdjust(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("id")
	if _, ok := s.store.User(userID); !ok {
		writeError(w, http.StatusNotFound, "用户不存在")
		return
	}
	var request store.Adjustment
	if !decodeJSON(w, r, &request) {
		return
	}
	request.PrimaryReason = strings.TrimSpace(request.PrimaryReason)
	for index := range request.SecondaryReasons {
		request.SecondaryReasons[index] = strings.TrimSpace(request.SecondaryReasons[index])
	}
	version, err := s.store.Adjust(userID, request)
	if errors.Is(err, store.ErrNoChange) {
		writeError(w, http.StatusConflict, "主因与次因未发生变化，无需创建新版本")
		return
	}
	if err != nil {
		writeStoreError(w, err)
		return
	}
	s.writeActionResponse(w, userID, true, "已保存人工复核版本 v"+itoa(version.Version), version)
}

func (s *Server) writeActionResponse(w http.ResponseWriter, userID string, changed bool, message string, latest domain.Classification) {
	user, ok := s.store.User(userID)
	if !ok {
		writeError(w, http.StatusNotFound, "用户不存在")
		return
	}
	history := s.store.History(userID)
	writeJSON(w, http.StatusOK, map[string]any{
		"changed": changed, "message": message, "user": user,
		"latest": latest, "history": history,
	})
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	digits := make([]byte, 0, 4)
	for value > 0 {
		digits = append([]byte{byte('0' + value%10)}, digits...)
		value /= 10
	}
	return string(digits)
}

package server

import (
	"errors"
	"net/http"

	"notemerger/internal/domain"
	"notemerger/internal/store"
)

type paragraphRef struct {
	ThemeID string `json:"themeId"`
}

type editRequest struct {
	ThemeID string `json:"themeId"`
	Text    string `json:"text"`
}

type acceptRequest struct {
	ThemeID  string `json:"themeId"`
	Accepted bool   `json:"accepted"`
}

type deleteRequest struct {
	ThemeID string `json:"themeId"`
	Deleted bool   `json:"deleted"`
}

type moveRequest struct {
	ThemeID       string `json:"themeId"`
	TargetThemeID string `json:"targetThemeId"`
	NewThemeName  string `json:"newThemeName"`
}

type renameRequest struct {
	Name string `json:"name"`
}

type versionRequest struct {
	Label string `json:"label"`
}

func (s *Server) acceptParagraph(w http.ResponseWriter, r *http.Request) {
	var req acceptRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	merge, err := s.store.SetAccepted(
		r.PathValue("id"), req.ThemeID, r.PathValue("paragraphId"), req.Accepted,
	)
	respondMerge(w, merge, err)
}

func (s *Server) editParagraph(w http.ResponseWriter, r *http.Request) {
	var req editRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Text == "" {
		writeError(w, http.StatusBadRequest, "text 不能为空")
		return
	}
	merge, err := s.store.EditParagraph(
		r.PathValue("id"), req.ThemeID, r.PathValue("paragraphId"), req.Text,
	)
	respondMerge(w, merge, err)
}

func (s *Server) deleteParagraph(w http.ResponseWriter, r *http.Request) {
	var req deleteRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	merge, err := s.store.SetDeleted(
		r.PathValue("id"), req.ThemeID, r.PathValue("paragraphId"), true,
	)
	respondMerge(w, merge, err)
}

func (s *Server) restoreParagraph(w http.ResponseWriter, r *http.Request) {
	var req paragraphRef
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	merge, err := s.store.SetDeleted(
		r.PathValue("id"), req.ThemeID, r.PathValue("paragraphId"), false,
	)
	respondMerge(w, merge, err)
}

func (s *Server) moveParagraph(w http.ResponseWriter, r *http.Request) {
	var req moveRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.TargetThemeID == "" && req.NewThemeName == "" {
		writeError(w, http.StatusBadRequest, "需要 targetThemeId 或 newThemeName")
		return
	}
	merge, err := s.store.MoveParagraph(
		r.PathValue("id"), req.ThemeID, r.PathValue("paragraphId"),
		req.TargetThemeID, req.NewThemeName,
	)
	respondMerge(w, merge, err)
}

func (s *Server) renameTheme(w http.ResponseWriter, r *http.Request) {
	var req renameRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Name == "" {
		writeError(w, http.StatusBadRequest, "name 不能为空")
		return
	}
	merge, err := s.store.RenameTheme(r.PathValue("id"), r.PathValue("themeId"), req.Name)
	respondMerge(w, merge, err)
}

func (s *Server) saveVersion(w http.ResponseWriter, r *http.Request) {
	var req versionRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	merge, err := s.store.SaveVersion(r.PathValue("id"), req.Label)
	respondMerge(w, merge, err)
}

func (s *Server) finalize(w http.ResponseWriter, r *http.Request) {
	merge, err := s.store.Finalize(r.PathValue("id"))
	respondMerge(w, merge, err)
}

func (s *Server) reopen(w http.ResponseWriter, r *http.Request) {
	merge, err := s.store.Reopen(r.PathValue("id"))
	respondMerge(w, merge, err)
}

func respondMerge(w http.ResponseWriter, merge domain.Merge, err error) {
	if err == nil {
		writeJSON(w, http.StatusOK, merge)
		return
	}
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "资源不存在")
	case errors.Is(err, store.ErrDeletedParagraph):
		writeError(w, http.StatusConflict, err.Error())
	default:
		writeError(w, http.StatusBadRequest, err.Error())
	}
}

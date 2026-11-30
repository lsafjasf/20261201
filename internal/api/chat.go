package api

import (
	"net/http"
	"strings"

	"kbqa/internal/store"
)

type createSessionRequest struct {
	Question string `json:"question"`
}

type askRequest struct {
	Question string `json:"question"`
}

func (s *Server) handleListSessions(w http.ResponseWriter, _ *http.Request) {
	sessions := s.DB.ListSessions()
	type item struct {
		ID        string `json:"id"`
		Title     string `json:"title"`
		Turns     int    `json:"turns"`
		UpdatedAt string `json:"updatedAt"`
	}
	out := make([]item, 0, len(sessions))
	for _, sess := range sessions {
		out = append(out, item{
			ID:        sess.ID,
			Title:     sess.Title,
			Turns:     len(sess.Messages),
			UpdatedAt: sess.UpdatedAt.Format("2006-01-02 15:04:05"),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"sessions": out})
}

func (s *Server) handleGetSession(w http.ResponseWriter, r *http.Request) {
	sess, err := s.DB.GetSession(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "会话不存在")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"session": sess})
}

// handleCreateSession starts a conversation and immediately answers the first
// question, so the UI needs one round trip for the full first turn.
func (s *Server) handleCreateSession(w http.ResponseWriter, r *http.Request) {
	var req createSessionRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "无效的 JSON 请求: "+err.Error())
		return
	}
	question := strings.TrimSpace(req.Question)
	if question == "" {
		writeError(w, http.StatusBadRequest, "question 不能为空")
		return
	}

	sess, err := s.DB.CreateSession(question)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.answerAndStore(w, sess.ID, question)
}

func (s *Server) handleAsk(w http.ResponseWriter, r *http.Request) {
	sessionID := r.PathValue("id")
	if _, err := s.DB.GetSession(sessionID); err != nil {
		writeError(w, http.StatusNotFound, "会话不存在")
		return
	}
	var req askRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "无效的 JSON 请求: "+err.Error())
		return
	}
	question := strings.TrimSpace(req.Question)
	if question == "" {
		writeError(w, http.StatusBadRequest, "question 不能为空")
		return
	}
	s.answerAndStore(w, sessionID, question)
}

func (s *Server) answerAndStore(w http.ResponseWriter, sessionID, question string) {
	sess, err := s.DB.GetSession(sessionID)
	if err != nil {
		writeError(w, http.StatusNotFound, "会话不存在")
		return
	}

	userMsg := store.Message{Role: "user", Text: question}
	if _, err := s.DB.AppendMessage(sessionID, userMsg); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	answer := s.Model.Answer(question, sess.Messages, s.DB.ListDocuments())
	assistantMsg := store.Message{
		Role:         "assistant",
		Text:         answer.Text,
		Citations:    answer.Citations,
		Insufficient: answer.Insufficient,
	}
	stored, err := s.DB.AppendMessage(sessionID, assistantMsg)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	updated, err := s.DB.GetSession(sessionID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"session": updated,
		"message": stored,
	})
}

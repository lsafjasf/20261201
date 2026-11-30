package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"handover/internal/mockmodel"
	"handover/internal/store"
)

type Server struct {
	Store *store.Store
	Mux   *http.ServeMux
}

func New(st *store.Store) *Server {
	s := &Server{Store: st, Mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) routes() {
	s.Mux.HandleFunc("GET /api/tickets", s.listTickets)
	s.Mux.HandleFunc("GET /api/tickets/{id}", s.getTicket)
	s.Mux.HandleFunc("POST /api/tickets/{id}/escalate", s.escalate)
	s.Mux.HandleFunc("GET /api/handovers", s.listHandovers)
	s.Mux.HandleFunc("GET /api/handovers/{id}", s.getHandover)
	s.Mux.HandleFunc("PUT /api/handovers/{id}", s.updateHandover)
	s.Mux.HandleFunc("POST /api/handovers/{id}/accept", s.acceptHandover)
	s.Mux.HandleFunc("GET /api/meta", s.meta)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func (s *Server) listTickets(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.Store.ListTickets())
}

func (s *Server) getTicket(w http.ResponseWriter, r *http.Request) {
	t, ok := s.Store.GetTicket(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "工单不存在")
		return
	}
	writeJSON(w, http.StatusOK, t)
}

type escalateReq struct {
	ToAgent string `json:"toAgent"`
	Reason  string `json:"reason"`
	Editor  string `json:"editor"`
}

func (s *Server) escalate(w http.ResponseWriter, r *http.Request) {
	var req escalateReq
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体格式错误: "+err.Error())
		return
	}
	req.ToAgent = strings.TrimSpace(req.ToAgent)
	req.Reason = strings.TrimSpace(req.Reason)
	if req.ToAgent == "" {
		writeError(w, http.StatusBadRequest, "请选择或填写接收人")
		return
	}
	t, ok := s.Store.GetTicket(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "工单不存在")
		return
	}

	draft := mockmodel.Generate(t, req.Reason)
	now := time.Now()
	h := &store.Handover{
		TicketID: t.ID, TicketSubject: t.Subject, Customer: t.Customer,
		Priority: t.Priority, Category: t.Category,
		FromAgent: firstNonEmpty(req.Editor, t.Assignee), ToAgent: req.ToAgent,
		Reason: req.Reason, Status: "pending", Draft: draft,
		Revisions: []store.Revision{{
			At: now, Editor: firstNonEmpty(req.Editor, t.Assignee),
			Action: "generate", Draft: draft,
			Note: "系统根据对话历史自动生成交接说明",
		}},
		CreatedAt: now,
	}
	created, err := s.Store.CreateHandover(h)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) listHandovers(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	items := s.Store.ListHandovers(store.HandoverFilter{
		Status:   strings.TrimSpace(q.Get("status")),
		TicketID: strings.TrimSpace(q.Get("ticketId")),
		ToAgent:  strings.TrimSpace(q.Get("toAgent")),
		Keyword:  strings.TrimSpace(q.Get("q")),
	})
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) getHandover(w http.ResponseWriter, r *http.Request) {
	h, ok := s.Store.GetHandover(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "交接记录不存在")
		return
	}
	writeJSON(w, http.StatusOK, h)
}

type updateReq struct {
	Draft  store.HandoverDraft `json:"draft"`
	Note   string              `json:"note"`
	Editor string              `json:"editor"`
}

func (s *Server) updateHandover(w http.ResponseWriter, r *http.Request) {
	var req updateReq
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体格式错误: "+err.Error())
		return
	}
	if err := validateDraft(req.Draft); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	h, err := s.Store.UpdateHandover(r.PathValue("id"), func(h *store.Handover) error {
		if h.Status != "pending" {
			return errors.New("交接已确认接手，内容不可再修改")
		}
		h.Draft = req.Draft
		h.Revisions = append(h.Revisions, store.Revision{
			At: time.Now(), Editor: firstNonEmpty(req.Editor, h.ToAgent),
			Action: "update", Draft: req.Draft,
			Note: strings.TrimSpace(req.Note),
		})
		return nil
	})
	if err != nil {
		s.handleMutateErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, h)
}

type acceptReq struct {
	Editor string `json:"editor"`
	Note   string `json:"note"`
}

func (s *Server) acceptHandover(w http.ResponseWriter, r *http.Request) {
	var req acceptReq
	if err := decode(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体格式错误: "+err.Error())
		return
	}
	h, err := s.Store.UpdateHandover(r.PathValue("id"), func(h *store.Handover) error {
		if h.Status != "pending" {
			return errors.New("该交接记录已确认接手，请勿重复操作")
		}
		now := time.Now()
		h.Status = "accepted"
		h.AcceptedAt = &now
		h.Revisions = append(h.Revisions, store.Revision{
			At: now, Editor: firstNonEmpty(req.Editor, h.ToAgent),
			Action: "accept", Draft: h.Draft,
			Note: strings.TrimSpace(req.Note),
		})
		return nil
	})
	if err != nil {
		s.handleMutateErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, h)
}

func (s *Server) handleMutateErr(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "交接记录不存在")
		return
	}
	writeError(w, http.StatusConflict, err.Error())
}

func validateDraft(d store.HandoverDraft) error {
	if strings.TrimSpace(d.Summary) == "" {
		return errors.New("交接摘要不能为空")
	}
	if len(d.Risks) == 0 || len(d.Commitments) == 0 || len(d.NextActions) == 0 {
		return errors.New("风险、客户承诺、下一步动作均至少保留一条")
	}
	return nil
}

func (s *Server) meta(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"agents":     s.Store.Agents(),
		"statuses":   []string{"pending", "accepted"},
		"priorities": []string{"紧急", "高", "中", "低"},
	})
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return "未署名"
}

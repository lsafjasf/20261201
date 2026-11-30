package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"ticketdispatch/internal/assignment"
	"ticketdispatch/internal/dispatch"
	"ticketdispatch/internal/domain"
)

type Server struct {
	service *dispatch.Service
}

type Summary struct {
	ActiveTickets     int `json:"activeTickets"`
	AssignedTickets   int `json:"assignedTickets"`
	AvailableCapacity int `json:"availableCapacity"`
	AtRiskTickets     int `json:"atRiskTickets"`
	TotalCapacity     int `json:"totalCapacity"`
	CurrentLoad       int `json:"currentLoad"`
}

type Bootstrap struct {
	Teams      []domain.Team   `json:"teams"`
	Tickets    []domain.Ticket `json:"tickets"`
	Summary    Summary         `json:"summary"`
	ServerTime time.Time       `json:"serverTime"`
}

type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type ErrorEnvelope struct {
	Error      APIError               `json:"error"`
	Assessment *domain.Assessment     `json:"assessment,omitempty"`
	Result     *dispatch.AssignResult `json:"result,omitempty"`
}

func New(service *dispatch.Service) *Server {
	return &Server{service: service}
}

func (s *Server) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("GET /api/bootstrap", s.bootstrap)
	mux.HandleFunc("GET /api/tickets/{id}/candidates", s.candidates)
	mux.HandleFunc("GET /api/tickets/{id}/history", s.history)
	mux.HandleFunc("POST /api/tickets/{id}/assign", s.assign)
	mux.HandleFunc("POST /api/tickets/{id}/status", s.updateStatus)
	mux.HandleFunc("POST /api/tickets/{id}/revalidate", s.revalidate)
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":     "ok",
		"serverTime": time.Now().UTC(),
	})
}

func (s *Server) bootstrap(w http.ResponseWriter, _ *http.Request) {
	state := s.service.Snapshot()
	summary := Summary{}
	for _, team := range state.Teams {
		for _, queue := range team.Queues {
			summary.TotalCapacity += queue.Capacity
			summary.CurrentLoad += queue.Load
			if queue.Capacity > queue.Load {
				summary.AvailableCapacity += queue.Capacity - queue.Load
			}
		}
	}
	now := time.Now().UTC()
	for _, ticket := range state.Tickets {
		if !ticket.IsActive() {
			continue
		}
		summary.ActiveTickets++
		if ticket.AssignedQueueID != "" {
			summary.AssignedTickets++
		}
		assessment := assignment.Evaluate(state.Teams, ticket, now)
		if ticket.AssignedQueueID == "" {
			if assessment.Status == domain.AssessmentBlocked {
				summary.AtRiskTickets++
			}
			continue
		}
		current, found := assignment.FindCandidate(assessment, ticket.AssignedTeamID, ticket.AssignedQueueID)
		if !found || !current.Eligible {
			summary.AtRiskTickets++
		}
	}
	writeJSON(w, http.StatusOK, Bootstrap{
		Teams:      state.Teams,
		Tickets:    state.Tickets,
		Summary:    summary,
		ServerTime: now,
	})
}

func (s *Server) candidates(w http.ResponseWriter, r *http.Request) {
	ticket, assessment, err := s.service.Candidates(r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ticket":     ticket,
		"assessment": assessment,
	})
}

func (s *Server) history(w http.ResponseWriter, r *http.Request) {
	history, err := s.service.History(r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, history)
}

func (s *Server) assign(w http.ResponseWriter, r *http.Request) {
	var request dispatch.AssignRequest
	if err := decodeBody(r, &request); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_request", err.Error(), nil, nil)
		return
	}
	result, err := s.service.Assign(r.PathValue("id"), request)
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) updateStatus(w http.ResponseWriter, r *http.Request) {
	var request dispatch.StatusRequest
	if err := decodeBody(r, &request); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_request", err.Error(), nil, nil)
		return
	}
	result, err := s.service.UpdateStatus(r.PathValue("id"), request)
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) revalidate(w http.ResponseWriter, r *http.Request) {
	var request struct {
		By string `json:"by"`
	}
	if err := decodeBody(r, &request); err != nil && !errors.Is(err, io.EOF) {
		writeAPIError(w, http.StatusBadRequest, "invalid_request", err.Error(), nil, nil)
		return
	}
	result, err := s.service.Revalidate(r.PathValue("id"), request.By)
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) writeServiceError(w http.ResponseWriter, err error) {
	var serviceError *dispatch.ServiceError
	if !errors.As(err, &serviceError) {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "服务暂时不可用，请稍后重试", nil, nil)
		return
	}
	status := errorStatus(serviceError.Code)
	writeAPIError(w, status, serviceError.Code, serviceError.Message, serviceError.Assessment, serviceError.Result)
}

func errorStatus(code string) int {
	switch code {
	case "ticket_not_found":
		return http.StatusNotFound
	case "invalid_request", "reason_required":
		return http.StatusBadRequest
	case "ticket_inactive", "no_eligible_team", "candidate_blocked",
		"candidate_not_found", "capacity_changed", "already_assigned", "current_is_optimal":
		return http.StatusConflict
	case "dispatch_failed":
		return http.StatusBadGateway
	default:
		return http.StatusInternalServerError
	}
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("请求体包含多余内容")
	}
	return nil
}

func writeAPIError(w http.ResponseWriter, status int, code, message string, assessment *domain.Assessment, result *dispatch.AssignResult) {
	writeJSON(w, status, ErrorEnvelope{
		Error:      APIError{Code: code, Message: message},
		Assessment: assessment,
		Result:     result,
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

package httpapi

import (
	"net/http"
	"time"

	"followup/internal/engine"
	"followup/internal/models"
)

func (s *Server) listCustomers(w http.ResponseWriter, r *http.Request) {
	data := s.store.Snapshot()
	writeJSON(w, http.StatusOK, data.Customers)
}

func (s *Server) getCustomer(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	data := s.store.Snapshot()
	customer := findCustomer(data.Customers, id)
	if customer == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "客户不存在"})
		return
	}
	writeJSON(w, http.StatusOK, customer)
}

type statusRequest struct {
	Status string `json:"status"`
}

func (s *Server) changeStatus(w http.ResponseWriter, r *http.Request) {
	var in statusRequest
	if !decode(w, r, &in) {
		return
	}
	customer, err := s.engine.ChangeCustomerStatus(r.PathValue("id"), in.Status)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, customer)
}

func (s *Server) listCommunications(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	data := s.store.Snapshot()
	out := make([]models.Communication, 0)
	for _, comm := range data.Communications {
		if comm.CustomerID == id {
			out = append(out, comm)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) listTasks(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	data := s.store.Snapshot()
	out := make([]revocableTask, 0)
	for _, task := range data.Tasks {
		if task.CustomerID == id {
			out = append(out, decorateTask(task, data))
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) listAllTasks(w http.ResponseWriter, r *http.Request) {
	data := s.store.Snapshot()
	out := make([]revocableTask, 0, len(data.Tasks))
	for _, task := range data.Tasks {
		out = append(out, decorateTask(task, data))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) calendar(w http.ResponseWriter, r *http.Request) {
	data := s.store.Snapshot()
	writeJSON(w, http.StatusOK, data.CalendarEvents)
}

func (s *Server) listSuggestions(w http.ResponseWriter, r *http.Request) {
	customerID := r.URL.Query().Get("customerId")
	data := s.store.Snapshot()
	out := make([]models.Suggestion, 0)
	for _, sug := range data.Suggestions {
		if customerID == "" || sug.CustomerID == customerID {
			out = append(out, sug)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

type generateRequest struct {
	CustomerID string `json:"customerId"`
}

func (s *Server) generate(w http.ResponseWriter, r *http.Request) {
	var in generateRequest
	if r.Body != nil && r.ContentLength != 0 {
		if !decode(w, r, &in) {
			return
		}
	}
	suggestions, err := s.engine.Generate(in.CustomerID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, suggestions)
}

type acceptRequest struct {
	ScheduledAt *time.Time `json:"scheduledAt"`
	Note        string     `json:"note"`
}

func (s *Server) accept(w http.ResponseWriter, r *http.Request) {
	var in acceptRequest
	if r.Body != nil && r.ContentLength != 0 {
		if !decode(w, r, &in) {
			return
		}
	}
	task, err := s.engine.Accept(r.PathValue("id"), engine.AcceptInput{
		ScheduledAt: in.ScheduledAt,
		Note:        in.Note,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, task)
}

type dismissRequest struct {
	Reason string `json:"reason"`
}

func (s *Server) dismiss(w http.ResponseWriter, r *http.Request) {
	var in dismissRequest
	if !decode(w, r, &in) {
		return
	}
	if err := s.engine.Dismiss(r.PathValue("id"), in.Reason); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "dismissed"})
}

type revokeRequest struct {
	Reason string `json:"reason"`
}

func (s *Server) revoke(w http.ResponseWriter, r *http.Request) {
	var in revokeRequest
	if !decode(w, r, &in) {
		return
	}
	task, err := s.engine.Revoke(r.PathValue("id"), in.Reason)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, task)
}

type taskStatusRequest struct {
	Status string `json:"status"`
}

func (s *Server) taskStatus(w http.ResponseWriter, r *http.Request) {
	var in taskStatusRequest
	if !decode(w, r, &in) {
		return
	}
	task, err := s.engine.UpdateTaskStatus(r.PathValue("id"), in.Status)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, task)
}

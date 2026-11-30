package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"
)

type Server struct {
	svc *Service
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, err error) {
	code := http.StatusBadRequest
	if errors.Is(err, ErrNotFound) {
		code = http.StatusNotFound
	}
	writeJSON(w, code, map[string]string{"error": err.Error()})
}

// GET /api/state?status=draft|sending|sent|failed
// 返回报价、客户与按状态筛选的跟进记录。
func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	var quotes []Quote
	var customers []Customer
	var followups []FollowUp
	s.svc.store.View(func(d *Data) {
		quotes = append(quotes, d.Quotes...)
		customers = append(customers, d.Customers...)
		for _, f := range d.FollowUps {
			if status == "" || f.Status == status {
				followups = append(followups, f)
			}
		}
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"quotes":    quotes,
		"customers": customers,
		"followups": followups,
		"sentMail":  s.svc.mailer.Sent,
		"now":       time.Now(),
	})
}

// POST /api/reminders/run 扫描有效期，生成提醒与草稿。
func (s *Server) handleRunReminders(w http.ResponseWriter, r *http.Request) {
	n, err := s.svc.GenerateReminders(time.Now())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"created": n})
}

// POST /api/followups/{id}/send 人工发送（幂等）。
func (s *Server) handleSend(w http.ResponseWriter, r *http.Request) {
	f, err := s.svc.Send(r.PathValue("id"), SourceManual)
	if err != nil {
		if f != nil { // 前置检查失败：返回记录 + 错误
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
				"error": err.Error(), "followup": f,
			})
			return
		}
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, f)
}

// POST /api/followups/{id}/retry 人工重试，成功后记录最终来源为 manual。
func (s *Server) handleRetry(w http.ResponseWriter, r *http.Request) {
	f, err := s.svc.Send(r.PathValue("id"), SourceManual)
	if err != nil && f == nil {
		writeErr(w, err)
		return
	}
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"error": err.Error(), "followup": f,
		})
		return
	}
	writeJSON(w, http.StatusOK, f)
}

// POST /api/followups/auto-send 系统自动发送到期草稿，来源记为 auto。
func (s *Server) handleAutoSend(w http.ResponseWriter, r *http.Request) {
	var ids []string
	s.svc.store.View(func(d *Data) {
		for _, f := range d.FollowUps {
			if f.Status == StatusDraft && !f.RemindAt.After(time.Now()) {
				ids = append(ids, f.ID)
			}
		}
	})
	results := map[string]string{}
	for _, id := range ids {
		if _, err := s.svc.Send(id, SourceAuto); err != nil {
			results[id] = err.Error()
		} else {
			results[id] = "sent"
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"processed": len(ids), "results": results})
}

func main() {
	store, err := OpenStore(dataPath())
	if err != nil {
		log.Fatal(err)
	}
	svc := NewService(store, MockModel{}, &MockMailer{Sent: []SentMail{}})
	srv := &Server{svc: svc}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/state", srv.handleState)
	mux.HandleFunc("POST /api/reminders/run", srv.handleRunReminders)
	mux.HandleFunc("POST /api/followups/auto-send", srv.handleAutoSend)
	mux.HandleFunc("POST /api/followups/{id}/send", srv.handleSend)
	mux.HandleFunc("POST /api/followups/{id}/retry", srv.handleRetry)
	mux.Handle("GET /", http.FileServer(http.Dir("static")))

	addr := ":" + envOr("PORT", "8080")
	log.Printf("报价跟进系统已启动: http://localhost%s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}

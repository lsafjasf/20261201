package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

type server struct {
	store      *Store
	summarizer Summarizer
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (s *server) routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/customers", s.handleCustomers)
	mux.HandleFunc("GET /api/timeline", s.handleTimeline)
	mux.HandleFunc("GET /api/summary", s.handleSummary)
	mux.HandleFunc("POST /api/events", s.handleIngest)
	mux.HandleFunc("POST /api/events/{id}/confirm", s.handleConfirm)
	mux.HandleFunc("POST /api/seed", s.handleSeed)
	mux.Handle("/", http.FileServer(http.Dir("static")))
	return mux
}

func (s *server) handleCustomers(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"customers": s.store.customers()})
}

func (s *server) handleTimeline(w http.ResponseWriter, r *http.Request) {
	customerID := r.URL.Query().Get("customer")
	if customerID == "" {
		writeErr(w, http.StatusBadRequest, "customer query param is required")
		return
	}
	writeJSON(w, http.StatusOK, s.store.timeline(customerID))
}

func (s *server) handleSummary(w http.ResponseWriter, r *http.Request) {
	customerID := r.URL.Query().Get("customer")
	if customerID == "" {
		writeErr(w, http.StatusBadRequest, "customer query param is required")
		return
	}
	tl := s.store.timeline(customerID)
	writeJSON(w, http.StatusOK, map[string]any{
		"customerId": customerID,
		"stages":     s.summarizer.Summarize(customerID, tl.Events),
	})
}

func (s *server) handleIngest(w http.ResponseWriter, r *http.Request) {
	var req IngestRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	res, err := s.store.ingest(req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	status := http.StatusCreated
	if res.Merged {
		status = http.StatusOK
	}
	writeJSON(w, status, res)
}

func (s *server) handleConfirm(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ev, err := s.store.confirm(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, ev)
}

func (s *server) handleSeed(w http.ResponseWriter, r *http.Request) {
	if err := s.store.reset(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	seed(s.store)
	writeJSON(w, http.StatusOK, map[string]string{"status": "seeded"})
}

// seed loads demo events in scrambled arrival order, including
// duplicate reports of the same event from different channels.
func seed(store *Store) {
	t := func(day int, hour int) time.Time {
		return time.Date(2026, 11, day, hour, 0, 0, 0, time.UTC)
	}
	demo := []IngestRequest{
		// Arrives first but happened on day 12 (out of order).
		{DedupKey: "c1-mail-3", CustomerID: "cust-001", Type: "email", Stage: "support",
			Title: "账单疑问跟进", Detail: "客户回复确认发票金额", EventTime: t(12, 10), Channel: "email", Status: "confirmed"},
		// Same underlying call reported by two channels -> dedupe.
		{DedupKey: "c1-call-1", CustomerID: "cust-001", Type: "call", Stage: "onboarding",
			Title: "首次 onboarding 电话", Detail: "介绍产品基础功能", EventTime: t(3, 9), Channel: "call", Status: "confirmed"},
		{DedupKey: "c1-ticket-1", CustomerID: "cust-001", Type: "ticket", Stage: "support",
			Title: "登录失败工单", Detail: "SSO 配置问题", EventTime: t(8, 14), Channel: "ticket", Status: "pending"},
		{DedupKey: "c1-call-1", CustomerID: "cust-001", Type: "call", Stage: "onboarding",
			Title: "首次 onboarding 电话", Detail: "介绍产品基础功能", EventTime: t(3, 9), Channel: "email", Status: "confirmed"},
		{DedupKey: "c1-mail-1", CustomerID: "cust-001", Type: "email", Stage: "onboarding",
			Title: "欢迎邮件", Detail: "发送入门资料", EventTime: t(1, 8), Channel: "email", Status: "confirmed"},
		{DedupKey: "c1-ticket-2", CustomerID: "cust-001", Type: "ticket", Stage: "renewal",
			Title: "续约报价咨询", Detail: "询问多年折扣", EventTime: t(20, 16), Channel: "ticket", Status: "pending"},
		// Exact duplicate report, same channel -> still one event.
		{DedupKey: "c1-mail-1", CustomerID: "cust-001", Type: "email", Stage: "onboarding",
			Title: "欢迎邮件", Detail: "发送入门资料", EventTime: t(1, 8), Channel: "email", Status: "confirmed"},
		{DedupKey: "c2-call-1", CustomerID: "cust-002", Type: "call", Stage: "active",
			Title: "季度回访", Detail: "使用情况良好", EventTime: t(5, 11), Channel: "call", Status: "confirmed"},
		{DedupKey: "c2-mail-1", CustomerID: "cust-002", Type: "email", Stage: "active",
			Title: "功能更新通知", Detail: "推送 v2.3 更新说明", EventTime: t(2, 9), Channel: "email", Status: "confirmed"},
	}
	for _, req := range demo {
		if _, err := store.ingest(req); err != nil {
			log.Printf("seed ingest failed: %v", err)
		}
	}
}

func main() {
	store, err := openStore("data/events.json")
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	if len(store.customers()) == 0 {
		log.Println("empty store, loading demo seed data")
		seed(store)
	}
	srv := &server{store: store, summarizer: MockSummarizer{}}

	addr := ":8090"
	if v := os.Getenv("ADDR"); v != "" {
		addr = v
	}
	log.Printf("timeline server listening on http://localhost%s", addr)
	log.Fatal(http.ListenAndServe(addr, logRequests(srv.routes())))
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			log.Printf("%s %s", r.Method, r.URL.Path)
		}
		next.ServeHTTP(w, r)
	})
}

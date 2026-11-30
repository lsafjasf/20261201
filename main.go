package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
)

func main() {
	dataDir := envOr("DATA_DIR", "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		log.Fatal(err)
	}

	cal, err := NewCalendarTool(filepath.Join(dataDir, "calendars.json"))
	if err != nil {
		log.Fatal(err)
	}
	store, err := NewStore(dataDir)
	if err != nil {
		log.Fatal(err)
	}
	model := NewModelTool(cal)
	h := &Handlers{store: store, cal: cal, model: model}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/participants", h.listParticipants)
	mux.HandleFunc("POST /api/slots", h.suggestSlots)
	mux.HandleFunc("GET /api/bookings", h.listBookings)
	mux.HandleFunc("POST /api/bookings", h.createBooking)
	mux.HandleFunc("POST /api/bookings/{id}/reschedule", h.rescheduleBooking)
	mux.HandleFunc("POST /api/bookings/{id}/cancel", h.cancelBooking)
	mux.Handle("GET /", http.FileServer(http.Dir("static")))

	addr := envOr("ADDR", ":8080")
	log.Printf("meeting scheduler listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

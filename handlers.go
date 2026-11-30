package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type Handlers struct {
	store *Store
	cal   *CalendarTool
	model *ModelTool
}

func writeJSONResponse(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSONResponse(w, status, map[string]string{"error": msg})
}

func (h *Handlers) listParticipants(w http.ResponseWriter, r *http.Request) {
	writeJSONResponse(w, http.StatusOK, h.cal.Participants())
}

type slotsRequest struct {
	ParticipantIDs  []string `json:"participantIds"`
	DurationMinutes int      `json:"durationMinutes"`
	PrepMinutes     int      `json:"prepMinutes"`
	Days            int      `json:"days"`
}

func (h *Handlers) suggestSlots(w http.ResponseWriter, r *http.Request) {
	var req slotsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if msg := validateTiming(req.DurationMinutes, req.PrepMinutes); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	if len(req.ParticipantIDs) == 0 {
		writeError(w, http.StatusBadRequest, "at least one participant is required")
		return
	}
	slots := h.model.SuggestSlots(req.ParticipantIDs, req.DurationMinutes, req.PrepMinutes, req.Days)
	writeJSONResponse(w, http.StatusOK, map[string]any{"slots": slots})
}

func validateTiming(durationMin, prepMin int) string {
	if durationMin < 15 || durationMin > 240 {
		return "durationMinutes must be between 15 and 240"
	}
	if prepMin < 0 || prepMin > 120 {
		return "prepMinutes must be between 0 and 120"
	}
	return ""
}

type bookingRequest struct {
	Title           string       `json:"title"`
	ParticipantIDs  []string     `json:"participantIds"`
	Start           string       `json:"start"` // RFC3339
	DurationMinutes int          `json:"durationMinutes"`
	PrepMinutes     int          `json:"prepMinutes"`
	Agenda          []AgendaItem `json:"agenda"`
}

func (req *bookingRequest) validate() (time.Time, string) {
	if strings.TrimSpace(req.Title) == "" {
		return time.Time{}, "title is required"
	}
	if len(req.ParticipantIDs) == 0 {
		return time.Time{}, "at least one participant is required"
	}
	if msg := validateTiming(req.DurationMinutes, req.PrepMinutes); msg != "" {
		return time.Time{}, msg
	}
	start, err := time.Parse(time.RFC3339, req.Start)
	if err != nil {
		return time.Time{}, "start must be RFC3339, e.g. 2026-12-02T09:00:00+08:00"
	}
	if start.Before(time.Now()) {
		return time.Time{}, "start must be in the future"
	}
	return start, ""
}

func (h *Handlers) resolveParticipants(ids []string) ([]Participant, error) {
	var out []Participant
	for _, id := range ids {
		p, ok := h.cal.participant(id)
		if !ok {
			return nil, fmt.Errorf("unknown participant %q", id)
		}
		out = append(out, p)
	}
	return out, nil
}

// recheckSlot re-evaluates occupancy right before committing. excludeBooking
// lets a reschedule ignore its own previously written busy blocks.
func (h *Handlers) recheckSlot(participantIDs []string, start time.Time, durationMin, prepMin int, excludeBooking string) SlotCandidate {
	slot := h.model.EvaluateSlot(participantIDs, start, durationMin, prepMin)
	if excludeBooking != "" {
		kept := slot.Conflicts[:0]
		for _, c := range slot.Conflicts {
			if c.BookingID != excludeBooking {
				kept = append(kept, c)
			}
		}
		slot.Conflicts = kept
		slot.Available = len(slot.Conflicts) == 0 && len(slot.OutsideHours) == 0
	}
	return slot
}

func (h *Handlers) createBooking(w http.ResponseWriter, r *http.Request) {
	var req bookingRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	start, msg := req.validate()
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	participants, err := h.resolveParticipants(req.ParticipantIDs)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	// Final occupancy check at commit time: the slot may have been taken
	// after the candidate list was shown to the user.
	slot := h.recheckSlot(req.ParticipantIDs, start, req.DurationMinutes, req.PrepMinutes, "")
	if !slot.Available {
		writeJSONResponse(w, http.StatusConflict, map[string]any{
			"error": "slot_unavailable",
			"slot":  slot,
		})
		return
	}
	booking := &Booking{
		Title:        strings.TrimSpace(req.Title),
		Participants: participants,
		Start:        slot.Start,
		End:          slot.End,
		PrepMinutes:  req.PrepMinutes,
		Agenda:       req.Agenda,
	}
	created, agenda, err := h.store.Create(booking, req.Agenda)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.blockCalendar(created)
	writeJSONResponse(w, http.StatusCreated, map[string]any{"booking": created, "agenda": agenda})
}

// blockCalendar writes busy blocks (prep buffer + meeting) to each
// participant's mock calendar.
func (h *Handlers) blockCalendar(b *Booking) {
	for _, p := range b.Participants {
		if b.PrepMinutes > 0 {
			h.cal.AddBusy(p.CalendarID, BusyEvent{
				ID:        b.ID + "-prep-" + p.ID,
				Title:     "准备: " + b.Title,
				Start:     b.Start.Add(-time.Duration(b.PrepMinutes) * time.Minute),
				End:       b.Start,
				BookingID: b.ID,
			})
		}
		h.cal.AddBusy(p.CalendarID, BusyEvent{
			ID:        b.ID + "-" + p.ID,
			Title:     b.Title,
			Start:     b.Start,
			End:       b.End,
			BookingID: b.ID,
		})
	}
}

func (h *Handlers) listBookings(w http.ResponseWriter, r *http.Request) {
	type view struct {
		*Booking
		Agenda *Agenda `json:"agendaDetail"`
	}
	var out []view
	for _, b := range h.store.List() {
		out = append(out, view{Booking: b, Agenda: h.store.AgendaFor(b.ID)})
	}
	writeJSONResponse(w, http.StatusOK, map[string]any{"bookings": out})
}

func (h *Handlers) rescheduleBooking(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	booking, err := h.store.Get(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "booking not found")
		return
	}
	if booking.Status == "cancelled" {
		writeError(w, http.StatusBadRequest, "cannot reschedule a cancelled booking")
		return
	}
	var req struct {
		Start string `json:"start"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	start, err := time.Parse(time.RFC3339, req.Start)
	if err != nil {
		writeError(w, http.StatusBadRequest, "start must be RFC3339")
		return
	}
	if start.Before(time.Now()) {
		writeError(w, http.StatusBadRequest, "start must be in the future")
		return
	}
	durationMin := int(booking.End.Sub(booking.Start).Minutes())
	var ids []string
	for _, p := range booking.Participants {
		ids = append(ids, p.ID)
	}
	// Re-check occupancy, ignoring this booking's own current blocks.
	slot := h.recheckSlot(ids, start, durationMin, booking.PrepMinutes, id)
	if !slot.Available {
		writeJSONResponse(w, http.StatusConflict, map[string]any{
			"error": "slot_unavailable",
			"slot":  slot,
		})
		return
	}
	if err := h.cal.RemoveBusyForBooking(id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	updated, agenda, err := h.store.Reschedule(id, slot.Start, slot.End)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.blockCalendar(updated)
	writeJSONResponse(w, http.StatusOK, map[string]any{"booking": updated, "agenda": agenda})
}

func (h *Handlers) cancelBooking(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	booking, err := h.store.Cancel(id)
	if errors.Is(err, ErrNotFound) {
		writeError(w, http.StatusNotFound, "booking not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.cal.RemoveBusyForBooking(id)
	writeJSONResponse(w, http.StatusOK, map[string]any{"booking": booking})
}

package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
)

type server struct {
	store *jsonStore
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

// eventView 是事件及其来源信息的时间线视图。
type eventView struct {
	DecisionEvent
	Topic      string `json:"topic"`
	SourceKind string `json:"sourceKind"`
	SourceName string `json:"sourceName"`
	Current    bool   `json:"current"`
	Superseded bool   `json:"superseded"`
}

// handleTimeline 返回按 Order 排序的时间线，可按来源类型过滤。
func (srv *server) handleTimeline(w http.ResponseWriter, r *http.Request) {
	kind := SourceKind(r.URL.Query().Get("source"))
	srv.store.mu.Lock()
	defer srv.store.mu.Unlock()

	superseded := map[string]bool{}
	for _, e := range srv.store.data.Events {
		if e.Supersedes != "" {
			superseded[e.Supersedes] = true
		}
	}
	topicOf, currentOf := map[string]string{}, map[string]string{}
	for _, d := range srv.store.data.Decisions {
		topicOf[d.ID], currentOf[d.ID] = d.Topic, d.CurrentID
	}

	events := append([]DecisionEvent(nil), srv.store.data.Events...)
	sort.SliceStable(events, func(i, j int) bool { return events[i].Order < events[j].Order })
	out := []eventView{}
	for _, e := range events {
		src := srv.store.findSource(e.SourceID)
		if src == nil || (kind != "" && src.Kind != kind) {
			continue
		}
		out = append(out, eventView{
			DecisionEvent: e,
			Topic:         topicOf[e.DecisionID],
			SourceKind:    string(src.Kind),
			SourceName:    src.Title,
			Current:       currentOf[e.DecisionID] == e.ID,
			Superseded:    superseded[e.ID],
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"events":    out,
		"decisions": srv.store.data.Decisions,
		"sources":   srv.store.data.Sources,
	})
}

// handleReorder 修复排序：把事件移动到目标序号，记录可恢复的调整。
func (srv *server) handleReorder(w http.ResponseWriter, r *http.Request) {
	var req struct {
		EventID string `json:"eventId"`
		ToOrder int    `json:"toOrder"`
		Note    string `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体无效")
		return
	}
	srv.store.mu.Lock()
	defer srv.store.mu.Unlock()

	events := srv.store.data.Events
	idx := -1
	for i, e := range events {
		if e.ID == req.EventID {
			idx = i
		}
	}
	if idx < 0 {
		writeErr(w, http.StatusNotFound, "事件不存在")
		return
	}
	if req.ToOrder < 1 || req.ToOrder > len(events) {
		writeErr(w, http.StatusBadRequest, "目标序号超出范围")
		return
	}
	prevOrders := map[string]int{}
	for _, e := range events {
		prevOrders[e.ID] = e.Order
	}
	moved := events[idx]
	events = append(events[:idx], events[idx+1:]...)
	to := req.ToOrder - 1
	if to > len(events) {
		to = len(events)
	}
	events = append(events[:to], append([]DecisionEvent{moved}, events[to:]...)...)
	for i := range events {
		events[i].Order = i + 1
	}
	srv.store.data.Events = events
	srv.recordAdjustmentLocked("reorder", req.EventID, req.Note, prevOrders)
	if err := srv.store.saveLocked(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (srv *server) recordAdjustmentLocked(typ, target, note string, prev any) {
	srv.store.data.Adjustments = append(srv.store.data.Adjustments, Adjustment{
		ID:        fmt.Sprintf("adj-%d", time.Now().UnixNano()),
		Type:      typ,
		TargetID:  target,
		Note:      note,
		Prev:      prev,
		CreatedAt: time.Now(),
	})
}

// handleRationale 保存或删除决策依据，均可恢复。
func (srv *server) handleRationale(w http.ResponseWriter, r *http.Request) {
	srv.store.mu.Lock()
	defer srv.store.mu.Unlock()
	switch r.Method {
	case http.MethodPost:
		var req struct {
			DecisionID string `json:"decisionId"`
			Text       string `json:"text"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Text) == "" {
			writeErr(w, http.StatusBadRequest, "依据内容不能为空")
			return
		}
		if srv.store.findDecision(req.DecisionID) == nil {
			writeErr(w, http.StatusNotFound, "决策不存在")
			return
		}
		ra := Rationale{
			ID:         fmt.Sprintf("rat-%d", time.Now().UnixNano()),
			DecisionID: req.DecisionID,
			Text:       strings.TrimSpace(req.Text),
			CreatedAt:  time.Now(),
		}
		srv.store.data.Rationales = append(srv.store.data.Rationales, ra)
		srv.recordAdjustmentLocked("rationale_add", ra.ID, "新增依据", nil)
	case http.MethodDelete:
		id := r.URL.Query().Get("id")
		for i, ra := range srv.store.data.Rationales {
			if ra.ID == id {
				srv.store.data.Rationales = append(srv.store.data.Rationales[:i], srv.store.data.Rationales[i+1:]...)
				srv.recordAdjustmentLocked("rationale_remove", id, "删除依据", ra)
				goto saved
			}
		}
		writeErr(w, http.StatusNotFound, "依据不存在")
		return
	}
saved:
	if err := srv.store.saveLocked(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

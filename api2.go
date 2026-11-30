package main

import (
	"encoding/json"
	"net/http"
)

// handleRationales 列出某决策的全部依据。
func (srv *server) handleRationales(w http.ResponseWriter, r *http.Request) {
	decisionID := r.URL.Query().Get("decisionId")
	srv.store.mu.Lock()
	defer srv.store.mu.Unlock()
	out := []Rationale{}
	for _, ra := range srv.store.data.Rationales {
		if decisionID == "" || ra.DecisionID == decisionID {
			out = append(out, ra)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// handleResolveDate 裁定日期冲突：选定一条主张为准，其余仍并列保留。
func (srv *server) handleResolveDate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		EventID string `json:"eventId"`
		Date    string `json:"date"`
		Note    string `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体无效")
		return
	}
	srv.store.mu.Lock()
	defer srv.store.mu.Unlock()
	ev := srv.store.findEvent(req.EventID)
	if ev == nil {
		writeErr(w, http.StatusNotFound, "事件不存在")
		return
	}
	found := false
	for _, c := range ev.Claims {
		if c.Date == req.Date {
			found = true
		}
	}
	if !found {
		writeErr(w, http.StatusBadRequest, "所选日期不在并列主张中")
		return
	}
	prev := append([]DateClaim(nil), ev.Claims...)
	kept := []DateClaim{}
	for _, c := range ev.Claims {
		if c.Date == req.Date {
			kept = append([]DateClaim{c}, kept...)
		} else {
			kept = append(kept, c)
		}
	}
	ev.Claims = kept
	ev.DateConf = false
	srv.recordAdjustmentLocked("date_resolve", req.EventID, req.Note, prev)
	if err := srv.store.saveLocked(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// handleAdjustments 列出全部调整记录。
func (srv *server) handleAdjustments(w http.ResponseWriter, r *http.Request) {
	srv.store.mu.Lock()
	defer srv.store.mu.Unlock()
	out := append([]Adjustment(nil), srv.store.data.Adjustments...)
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	writeJSON(w, http.StatusOK, out)
}

// handleRevert 恢复一次调整：把目标状态回滚到调整前。
func (srv *server) handleRevert(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体无效")
		return
	}
	srv.store.mu.Lock()
	defer srv.store.mu.Unlock()
	var adj *Adjustment
	for i := range srv.store.data.Adjustments {
		if srv.store.data.Adjustments[i].ID == req.ID {
			adj = &srv.store.data.Adjustments[i]
		}
	}
	if adj == nil {
		writeErr(w, http.StatusNotFound, "调整记录不存在")
		return
	}
	if adj.Reverted {
		writeErr(w, http.StatusConflict, "该调整已被恢复")
		return
	}
	if err := srv.revertLocked(adj); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	adj.Reverted = true
	if err := srv.store.saveLocked(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (srv *server) revertLocked(adj *Adjustment) error {
	switch adj.Type {
	case "reorder":
		raw, err := json.Marshal(adj.Prev)
		if err != nil {
			return err
		}
		var prev map[string]int
		if err := json.Unmarshal(raw, &prev); err != nil {
			return err
		}
		for i := range srv.store.data.Events {
			if o, ok := prev[srv.store.data.Events[i].ID]; ok {
				srv.store.data.Events[i].Order = o
			}
		}
	case "rationale_add":
		for i, ra := range srv.store.data.Rationales {
			if ra.ID == adj.TargetID {
				srv.store.data.Rationales = append(srv.store.data.Rationales[:i], srv.store.data.Rationales[i+1:]...)
				return nil
			}
		}
		return errString("依据已不存在，无需恢复")
	case "rationale_remove":
		raw, err := json.Marshal(adj.Prev)
		if err != nil {
			return err
		}
		var ra Rationale
		if err := json.Unmarshal(raw, &ra); err != nil {
			return err
		}
		srv.store.data.Rationales = append(srv.store.data.Rationales, ra)
	case "date_resolve":
		raw, err := json.Marshal(adj.Prev)
		if err != nil {
			return err
		}
		var prev []DateClaim
		if err := json.Unmarshal(raw, &prev); err != nil {
			return err
		}
		ev := srv.store.findEvent(adj.TargetID)
		if ev == nil {
			return errString("事件不存在")
		}
		ev.Claims = prev
		ev.DateConf = true
	default:
		return errString("未知的调整类型")
	}
	return nil
}

type errString string

func (e errString) Error() string { return string(e) }

// handleRebuild 重新运行 mock 引擎，从来源重建决策关系。
func (srv *server) handleRebuild(w http.ResponseWriter, r *http.Request) {
	srv.store.mu.Lock()
	defer srv.store.mu.Unlock()
	srv.store.rebuild()
	if err := srv.store.saveLocked(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

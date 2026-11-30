package main

import (
	"encoding/json"
	"net/http"
	"os"
	"time"
)

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

// handleState 返回前端所需的全部状态。
func (s *server) handleState(w http.ResponseWriter, r *http.Request) {
	snap := s.store.Snapshot()
	writeJSON(w, http.StatusOK, map[string]any{
		"items":    snap.Items,
		"versions": snap.Versions,
		"pending":  unresolved(snap.Pending),
	})
}

func unresolved(all []PendingConflict) []PendingConflict {
	out := []PendingConflict{}
	for _, c := range all {
		if !c.Resolved {
			out = append(out, c)
		}
	}
	return out
}

func (s *server) handleGetTranscript(w http.ResponseWriter, r *http.Request) {
	raw, err := os.ReadFile(s.transFile)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"transcript": string(raw)})
}

func (s *server) handlePutTranscript(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Transcript string `json:"transcript"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "无效的 JSON")
		return
	}
	if err := os.WriteFile(s.transFile, []byte(body.Transcript), 0o644); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleExtract 运行一次 mock 提取并保存版本。
func (s *server) handleExtract(w http.ResponseWriter, r *http.Request) {
	raw, err := os.ReadFile(s.transFile)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	extracted, sources := mockExtract(string(raw))
	var ver Version
	var conflicts []PendingConflict
	err = s.store.Update(func(st *Store) error {
		ver, conflicts = applyExtraction(st, extracted, sources, time.Now())
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"version": ver, "conflicts": conflicts})
}

package main

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"
)

// handleConfirm 人工确认某条目的负责人和/或截止日期。
func (s *server) handleConfirm(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		Assignee *string `json:"assignee"`
		DueDate  *string `json:"dueDate"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "无效的 JSON")
		return
	}
	found := false
	err := s.store.Update(func(st *Store) error {
		for i := range st.Items {
			if st.Items[i].ID != id {
				continue
			}
			if body.Assignee != nil {
				st.Items[i].Assignee = *body.Assignee
				st.Items[i].AssigneeConfirmed = true
			}
			if body.DueDate != nil {
				st.Items[i].DueDate = *body.DueDate
				st.Items[i].DueConfirmed = true
			}
			st.Items[i].UpdatedAt = time.Now()
			found = true
			return nil
		}
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !found {
		writeErr(w, http.StatusNotFound, "条目不存在")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleResolve 处理待确认冲突：accept=true 采用提取值，否则保留现值。
func (s *server) handleResolve(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		Accept bool `json:"accept"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "无效的 JSON")
		return
	}
	found := false
	err := s.store.Update(func(st *Store) error {
		for i := range st.Pending {
			c := &st.Pending[i]
			if c.ID != id || c.Resolved {
				continue
			}
			c.Resolved = true
			c.Accepted = body.Accept
			found = true
			if body.Accept {
				for j := range st.Items {
					if st.Items[j].ID != c.ItemID {
						continue
					}
					switch c.Field {
					case "assignee":
						st.Items[j].Assignee = c.Incoming
					case "dueDate":
						st.Items[j].DueDate = c.Incoming
					}
					st.Items[j].UpdatedAt = time.Now()
				}
			}
			return nil
		}
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !found {
		writeErr(w, http.StatusNotFound, "冲突不存在或已处理")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *server) handleVersion(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的版本号")
		return
	}
	snap := s.store.Snapshot()
	for _, v := range snap.Versions {
		if v.ID == id {
			writeJSON(w, http.StatusOK, v)
			return
		}
	}
	writeErr(w, http.StatusNotFound, "版本不存在")
}

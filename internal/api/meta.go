package api

import (
	"net/http"
	"sort"

	"content-calendar/internal/model"
)

// meta returns filter option lists derived from the current dataset.
func (s *Server) meta(w http.ResponseWriter, r *http.Request) {
	activities := map[string]bool{}
	owners := map[string]bool{}
	for _, t := range s.db.List() {
		if t.Activity != "" {
			activities[t.Activity] = true
		}
		if t.Owner != "" {
			owners[t.Owner] = true
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"types": []model.TaskType{
			model.TypeAsset, model.TypeApproval, model.TypeCampaign, model.TypePublishing,
		},
		"statuses": []model.Status{
			model.StatusPlanned, model.StatusInProgress, model.StatusDelayed, model.StatusDone,
		},
		"activities": sortedKeys(activities),
		"owners":     sortedKeys(owners),
	})
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

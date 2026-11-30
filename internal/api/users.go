package api

import (
	"net/http"
	"sort"
	"strings"

	"churnlens/internal/classifier"
	"churnlens/internal/domain"
)

type userRecord struct {
	User         domain.User            `json:"user"`
	Latest       *domain.Classification `json:"latest,omitempty"`
	VersionCount int                    `json:"versionCount"`
}

type metaResponse struct {
	Reasons   []domain.ReasonMeta `json:"reasons"`
	Engines   engineMeta          `json:"engines"`
	DateRange struct {
		Earliest string `json:"earliest"`
		Latest   string `json:"latest"`
	} `json:"dateRange"`
}

type engineMeta struct {
	Strategies    []string            `json:"strategies"`
	RuleVersions  []string            `json:"ruleVersions"`
	ModelVersions []string            `json:"modelVersions"`
	Default       domain.EngineConfig `json:"default"`
}

func (s *Server) handleMeta(w http.ResponseWriter, r *http.Request) {
	users := s.store.Users()
	response := metaResponse{
		Reasons: domain.ReasonCatalog,
		Engines: engineMeta{
			Strategies: classifier.Strategies, RuleVersions: classifier.RuleVersions,
			ModelVersions: classifier.ModelVersions, Default: classifier.DefaultConfig(),
		},
	}
	for index, user := range users {
		if index == 0 || user.ChurnDate < response.DateRange.Earliest {
			response.DateRange.Earliest = user.ChurnDate
		}
		if index == 0 || user.ChurnDate > response.DateRange.Latest {
			response.DateRange.Latest = user.ChurnDate
		}
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleUsers(w http.ResponseWriter, r *http.Request) {
	dateFilter, err := parseDateRange(r.URL.Query().Get("from"), r.URL.Query().Get("to"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	reason := strings.TrimSpace(r.URL.Query().Get("reason"))
	if reason != "" && !domain.ValidReason(reason) {
		writeError(w, http.StatusBadRequest, "原因筛选值无效")
		return
	}
	query := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("query")))
	records := s.userRecords()
	filtered := make([]userRecord, 0, len(records))
	for _, record := range records {
		if !dateFilter.includes(record.User.ChurnDate) {
			continue
		}
		if query != "" && !matchesQuery(record, query) {
			continue
		}
		if reason != "" && !hasReason(record, reason) {
			continue
		}
		filtered = append(filtered, record)
	}
	sort.SliceStable(filtered, func(i, j int) bool {
		if filtered[i].User.ChurnDate != filtered[j].User.ChurnDate {
			return filtered[i].User.ChurnDate > filtered[j].User.ChurnDate
		}
		return filtered[i].User.ID < filtered[j].User.ID
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"users": filtered, "total": len(filtered), "from": dateFilter.From, "to": dateFilter.To,
	})
}

func (s *Server) handleUserDetail(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("id")
	user, ok := s.store.User(userID)
	if !ok {
		writeError(w, http.StatusNotFound, "用户不存在")
		return
	}
	history := s.store.History(userID)
	var latest *domain.Classification
	if len(history) > 0 {
		value := history[0]
		latest = &value
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user": user, "latest": latest, "history": history,
	})
}

func (s *Server) userRecords() []userRecord {
	users := s.store.Users()
	result := make([]userRecord, 0, len(users))
	for _, user := range users {
		history := s.store.History(user.ID)
		record := userRecord{User: user, VersionCount: len(history)}
		if len(history) > 0 {
			latest := history[0]
			record.Latest = &latest
		}
		result = append(result, record)
	}
	return result
}

func matchesQuery(record userRecord, query string) bool {
	fields := []string{
		record.User.ID, record.User.Name, record.User.Company, record.User.Owner, record.User.Plan,
	}
	if record.Latest != nil {
		fields = append(fields, record.Latest.Note, record.Latest.ChangeSummary)
		for _, reason := range record.Latest.Reasons {
			fields = append(fields, reason.Label, reason.Summary)
		}
	}
	for _, field := range fields {
		if strings.Contains(strings.ToLower(field), query) {
			return true
		}
	}
	return false
}

func hasReason(record userRecord, code string) bool {
	if record.Latest == nil {
		return false
	}
	for _, reasonCode := range record.Latest.ReasonCodes() {
		if reasonCode == code {
			return true
		}
	}
	return false
}

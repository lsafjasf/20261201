package api

import (
	"math"
	"net/http"
	"time"

	"churnlens/internal/domain"
)

type reasonCount struct {
	Code  string `json:"code"`
	Label string `json:"label"`
	Count int    `json:"count"`
}

type trendBucket struct {
	Period      string         `json:"period"`
	Label       string         `json:"label"`
	Total       int            `json:"total"`
	MultiReason int            `json:"multiReason"`
	Primary     map[string]int `json:"primary"`
	Secondary   map[string]int `json:"secondary"`
}

type analyticsResponse struct {
	From             string        `json:"from"`
	To               string        `json:"to"`
	TotalUsers       int           `json:"totalUsers"`
	TotalMRR         int           `json:"totalMrr"`
	MultiReasonUsers int           `json:"multiReasonUsers"`
	MultiReasonRate  float64       `json:"multiReasonRate"`
	AverageReasons   float64       `json:"averageReasons"`
	Primary          []reasonCount `json:"primary"`
	Secondary        []reasonCount `json:"secondary"`
	Trend            []trendBucket `json:"trend"`
}

func (s *Server) handleAnalytics(w http.ResponseWriter, r *http.Request) {
	dateFilter, err := parseDateRange(r.URL.Query().Get("from"), r.URL.Query().Get("to"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	records := s.userRecords()
	filtered := make([]userRecord, 0, len(records))
	for _, record := range records {
		if dateFilter.includes(record.User.ChurnDate) {
			filtered = append(filtered, record)
		}
	}
	from, to := analyticsBounds(filtered, dateFilter, records)
	response := analyticsResponse{
		From: from, To: to,
		Primary:   make([]reasonCount, 0, len(domain.ReasonCatalog)),
		Secondary: make([]reasonCount, 0, len(domain.ReasonCatalog)),
		Trend:     make([]trendBucket, 0),
	}
	primaryCounts := map[string]int{}
	secondaryCounts := map[string]int{}
	totalReasons := 0
	for _, record := range filtered {
		response.TotalUsers++
		response.TotalMRR += record.User.MRR
		if record.Latest == nil {
			continue
		}
		totalReasons += len(record.Latest.Reasons)
		primaryCounts[record.Latest.PrimaryReason]++
		if len(record.Latest.Reasons) > 1 {
			response.MultiReasonUsers++
		}
		for _, code := range record.Latest.SecondaryCodes() {
			secondaryCounts[code]++
		}
	}
	if response.TotalUsers > 0 {
		response.MultiReasonRate = round1(float64(response.MultiReasonUsers) / float64(response.TotalUsers) * 100)
		response.AverageReasons = round1(float64(totalReasons) / float64(response.TotalUsers))
	}
	for _, reason := range domain.ReasonCatalog {
		response.Primary = append(response.Primary, reasonCount{
			Code: reason.Code, Label: reason.Label, Count: primaryCounts[reason.Code],
		})
		response.Secondary = append(response.Secondary, reasonCount{
			Code: reason.Code, Label: reason.Label, Count: secondaryCounts[reason.Code],
		})
	}
	response.Trend = buildTrend(filtered, from, to)
	writeJSON(w, http.StatusOK, response)
}

func analyticsBounds(filtered []userRecord, filter dateRange, all []userRecord) (string, string) {
	from, to := filter.From, filter.To
	if from == "" || to == "" {
		earliest, latest := "", ""
		for index, record := range all {
			if index == 0 || record.User.ChurnDate < earliest {
				earliest = record.User.ChurnDate
			}
			if index == 0 || record.User.ChurnDate > latest {
				latest = record.User.ChurnDate
			}
		}
		if from == "" {
			from = earliest
		}
		if to == "" {
			to = latest
		}
	}
	if from == "" || to == "" {
		return from, to
	}
	return from, to
}

func buildTrend(records []userRecord, from, to string) []trendBucket {
	if from == "" || to == "" {
		return []trendBucket{}
	}
	start, err := time.Parse("2006-01-02", from)
	if err != nil {
		return []trendBucket{}
	}
	end, err := time.Parse("2006-01-02", to)
	if err != nil {
		return []trendBucket{}
	}
	start = time.Date(start.Year(), start.Month(), 1, 0, 0, 0, 0, time.UTC)
	end = time.Date(end.Year(), end.Month(), 1, 0, 0, 0, 0, time.UTC)
	buckets := make([]trendBucket, 0, 24)
	index := map[string]int{}
	for cursor := start; !cursor.After(end) && len(buckets) < 60; cursor = cursor.AddDate(0, 1, 0) {
		period := cursor.Format("2006-01")
		index[period] = len(buckets)
		buckets = append(buckets, trendBucket{
			Period: period, Label: cursor.Format("01月"),
			Primary: map[string]int{}, Secondary: map[string]int{},
		})
	}
	for _, record := range records {
		period := record.User.ChurnDate[:7]
		bucketIndex, ok := index[period]
		if !ok {
			continue
		}
		bucket := &buckets[bucketIndex]
		bucket.Total++
		if record.Latest == nil {
			continue
		}
		if len(record.Latest.Reasons) > 1 {
			bucket.MultiReason++
		}
		bucket.Primary[record.Latest.PrimaryReason]++
		for _, code := range record.Latest.SecondaryCodes() {
			bucket.Secondary[code]++
		}
	}
	return buckets
}

func round1(value float64) float64 {
	return math.Round(value*10) / 10
}

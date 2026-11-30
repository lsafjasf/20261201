package main

import "net/http"

type impactItem struct {
	ArticleID      string             `json:"articleId"`
	Title          string             `json:"title"`
	AdoptedVersion int                `json:"adoptedVersion"`
	CurrentVersion int                `json:"currentVersion"`
	Results        []SentenceFindings `json:"results"`
}

// impact 找出采纳过旧版本规范的已发布文章，并用当前版本重新检查。
func (srv *server) impact(w http.ResponseWriter, r *http.Request) {
	ruleSetID := r.URL.Query().Get("ruleSetId")
	if ruleSetID == "" {
		writeErr(w, 400, errString("ruleSetId is required"))
		return
	}
	srv.store.mu.RLock()
	defer srv.store.mu.RUnlock()
	rs, err := srv.store.findRuleSet(ruleSetID)
	if err != nil {
		writeErr(w, 404, err)
		return
	}
	exceptions := srv.store.approvedExceptions(rs.ID)
	items := []impactItem{}
	for _, a := range srv.store.Articles {
		if a.Status != "published" {
			continue
		}
		maxAdopted := 0
		for _, ad := range a.Adoptions {
			if ad.RuleSetID == rs.ID && ad.RuleSetVersion > maxAdopted {
				maxAdopted = ad.RuleSetVersion
			}
		}
		if maxAdopted == 0 || maxAdopted >= rs.Version {
			continue
		}
		results := checkText(a.Body, rs, exceptions)
		if len(results) == 0 {
			continue
		}
		items = append(items, impactItem{
			ArticleID: a.ID, Title: a.Title,
			AdoptedVersion: maxAdopted, CurrentVersion: rs.Version,
			Results: results,
		})
	}
	writeJSON(w, 200, items)
}

type errString string

func (e errString) Error() string { return string(e) }

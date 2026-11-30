package main

import (
	"errors"
	"net/http"
	"time"
)

type checkRequest struct {
	Text        string `json:"text"`
	ArticleID   string `json:"articleId"`
	RuleSetID   string `json:"ruleSetId"`
	Channel     string `json:"channel"`
	Audience    string `json:"audience"`
	ArticleType string `json:"articleType"`
}

type checkResponse struct {
	RuleSetID      string             `json:"ruleSetId"`
	RuleSetName    string             `json:"ruleSetName"`
	RuleSetVersion int                `json:"ruleSetVersion"`
	Results        []SentenceFindings `json:"results"`
}

// check 按显式 ruleSetId 或渠道/受众/类型选择规范并执行检查。
func (srv *server) check(w http.ResponseWriter, r *http.Request) {
	var req checkRequest
	if err := decode(r, &req); err != nil {
		writeErr(w, 400, err)
		return
	}
	srv.store.mu.RLock()
	defer srv.store.mu.RUnlock()
	text := req.Text
	if req.ArticleID != "" {
		a, err := srv.store.findArticle(req.ArticleID)
		if err != nil {
			writeErr(w, 404, err)
			return
		}
		text = a.Body
		if req.Channel == "" {
			req.Channel = a.Channel
		}
		if req.Audience == "" {
			req.Audience = a.Audience
		}
		if req.ArticleType == "" {
			req.ArticleType = a.ArticleType
		}
	}
	if text == "" {
		writeErr(w, 400, errors.New("empty text"))
		return
	}
	var rs *RuleSet
	var err error
	if req.RuleSetID != "" {
		rs, err = srv.store.findRuleSet(req.RuleSetID)
	} else {
		rs, err = srv.store.selectRuleSet(req.Channel, req.Audience, req.ArticleType)
	}
	if err != nil {
		writeErr(w, 404, err)
		return
	}
	results := checkText(text, rs, srv.store.approvedExceptions(rs.ID))
	writeJSON(w, 200, checkResponse{
		RuleSetID: rs.ID, RuleSetName: rs.Name,
		RuleSetVersion: rs.Version, Results: results,
	})
}

// adoptFinding 记录编辑采纳，保留当时的规范版本。
func (srv *server) adoptFinding(w http.ResponseWriter, r *http.Request) {
	var ad Adoption
	if err := decode(r, &ad); err != nil {
		writeErr(w, 400, err)
		return
	}
	srv.store.mu.Lock()
	defer srv.store.mu.Unlock()
	a, err := srv.store.findArticle(r.PathValue("id"))
	if err != nil {
		writeErr(w, 404, err)
		return
	}
	ad.At = time.Now()
	a.Adoptions = append(a.Adoptions, ad)
	if err := srv.store.save(); err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 201, ad)
}

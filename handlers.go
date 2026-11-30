package main

import (
	"encoding/json"
	"net/http"
	"strings"
)

type server struct {
	st *store
}

func writeJSONResp(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSONResp(w, code, map[string]string{"error": msg})
}

func (sv *server) routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/scripts", sv.listScripts)
	mux.HandleFunc("POST /api/scripts", sv.createScript)
	mux.HandleFunc("GET /api/scripts/{id}", sv.getScript)
	mux.HandleFunc("POST /api/scripts/{id}/versions", sv.createOriginal)
	mux.HandleFunc("POST /api/scripts/{id}/generate", sv.generate)
	mux.HandleFunc("POST /api/versions/{id}/edit", sv.editVersion)
	mux.HandleFunc("GET /api/compare", sv.compare)
	mux.HandleFunc("PUT /api/scripts/{id}/facts/{factId}", sv.updateFact)
	return mux
}

func (sv *server) listScripts(w http.ResponseWriter, r *http.Request) {
	sv.st.mu.Lock()
	defer sv.st.mu.Unlock()
	out := []*Script{}
	for _, sc := range sv.st.Scripts {
		out = append(out, sc)
	}
	writeJSONResp(w, 200, out)
}

func (sv *server) createScript(w http.ResponseWriter, r *http.Request) {
	var sc Script
	if err := json.NewDecoder(r.Body).Decode(&sc); err != nil {
		writeErr(w, 400, "请求体不是合法 JSON")
		return
	}
	if sc.Name == "" || sc.Channel == "" {
		writeErr(w, 400, "名称与渠道必填")
		return
	}
	if _, ok := channelRules[sc.Channel]; !ok {
		writeErr(w, 400, "渠道必须是 email / phone / sms")
		return
	}
	sv.st.mu.Lock()
	defer sv.st.mu.Unlock()
	sc.ID = sv.st.nextIDLocked("sc")
	sc.CreatedAt = nowISO()
	for i := range sc.Facts {
		if sc.Facts[i].ID == "" {
			sc.Facts[i].ID = sv.st.nextIDLocked("f")
		}
	}
	sv.st.Scripts[sc.ID] = &sc
	if err := sv.st.saveLocked(); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSONResp(w, 201, &sc)
}

func (sv *server) getScript(w http.ResponseWriter, r *http.Request) {
	sv.st.mu.Lock()
	defer sv.st.mu.Unlock()
	sc, ok := sv.st.Scripts[r.PathValue("id")]
	if !ok {
		writeErr(w, 404, "话术不存在")
		return
	}
	writeJSONResp(w, 200, map[string]any{
		"script":   sc,
		"versions": sv.st.versionsOfLocked(sc.ID),
	})
}

// newVersionLocked 构造一个不可变版本,自动做事实比对与渠道校验。
func (sv *server) newVersionLocked(sc *Script, parentID, branch, source, text, note string) *Version {
	v := &Version{
		ID:        sv.st.nextIDLocked("v"),
		ScriptID:  sc.ID,
		ParentID:  parentID,
		Branch:    branch,
		Source:    source,
		Text:      text,
		Note:      note,
		CreatedAt: nowISO(),
	}
	if parentID != "" {
		if p, ok := sv.st.Versions[parentID]; ok {
			v.AddedCommitments, v.OmittedFacts = diffFacts(sc, p.Text, text)
		}
	}
	v.Checks = checkChannel(sc, text)
	sv.st.Versions[v.ID] = v
	return v
}

// createOriginal 登记原始话术版本(版本树根节点)。
func (sv *server) createOriginal(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Text) == "" {
		writeErr(w, 400, "text 必填")
		return
	}
	sv.st.mu.Lock()
	defer sv.st.mu.Unlock()
	sc, ok := sv.st.Scripts[r.PathValue("id")]
	if !ok {
		writeErr(w, 404, "话术不存在")
		return
	}
	v := sv.newVersionLocked(sc, "", "main", "original", req.Text, "原始版本")
	if err := sv.st.saveLocked(); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSONResp(w, 201, v)
}

// generate 用本地 mock 模型基于某个父版本生成新版本,并标出新增承诺/遗漏事实。
func (sv *server) generate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ParentID string `json:"parentId"`
		Style    string `json:"style"` // formal | concise | warm
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "请求体不是合法 JSON")
		return
	}
	sv.st.mu.Lock()
	defer sv.st.mu.Unlock()
	sc, ok := sv.st.Scripts[r.PathValue("id")]
	if !ok {
		writeErr(w, 404, "话术不存在")
		return
	}
	parent, ok := sv.st.Versions[req.ParentID]
	if !ok || parent.ScriptID != sc.ID {
		writeErr(w, 404, "父版本不存在")
		return
	}
	text := mockRewrite(sc, parent.Text, req.Style)
	branch := "gen-" + req.Style
	v := sv.newVersionLocked(sc, parent.ID, branch, "generated", text, "mock 模型生成("+req.Style+")")
	if err := sv.st.saveLocked(); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSONResp(w, 201, v)
}

// editVersion 人工修改:总是创建新分支版本,绝不覆盖原版本。
func (sv *server) editVersion(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Text string `json:"text"`
		Note string `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Text) == "" {
		writeErr(w, 400, "text 必填")
		return
	}
	sv.st.mu.Lock()
	defer sv.st.mu.Unlock()
	parent, ok := sv.st.Versions[r.PathValue("id")]
	if !ok {
		writeErr(w, 404, "版本不存在")
		return
	}
	sc := sv.st.Scripts[parent.ScriptID]
	branch := "human-" + parent.ID[len(parent.ID)-4:]
	v := sv.newVersionLocked(sc, parent.ID, branch, "human", req.Text, req.Note)
	if err := sv.st.saveLocked(); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSONResp(w, 201, v)
}

// compare 只读比较两个版本,不修改任何数据。
func (sv *server) compare(w http.ResponseWriter, r *http.Request) {
	aID, bID := r.URL.Query().Get("a"), r.URL.Query().Get("b")
	sv.st.mu.Lock()
	defer sv.st.mu.Unlock()
	a, okA := sv.st.Versions[aID]
	b, okB := sv.st.Versions[bID]
	if !okA || !okB {
		writeErr(w, 404, "版本不存在")
		return
	}
	writeJSONResp(w, 200, map[string]any{
		"a":    a,
		"b":    b,
		"diff": lineDiff(a.Text, b.Text),
	})
}

// updateFact 修改共享事实,并标记所有包含旧值的受影响版本。
func (sv *server) updateFact(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Value string `json:"value"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Value == "" {
		writeErr(w, 400, "value 必填")
		return
	}
	sv.st.mu.Lock()
	defer sv.st.mu.Unlock()
	sc, ok := sv.st.Scripts[r.PathValue("id")]
	if !ok {
		writeErr(w, 404, "话术不存在")
		return
	}
	var fact *Fact
	for i := range sc.Facts {
		if sc.Facts[i].ID == r.PathValue("factId") {
			fact = &sc.Facts[i]
			break
		}
	}
	if fact == nil {
		writeErr(w, 404, "事实不存在")
		return
	}
	old := fact.Value
	fact.Value = req.Value
	affected := []string{}
	for _, v := range sv.st.Versions {
		if v.ScriptID != sc.ID || old == "" || !strings.Contains(v.Text, old) {
			continue
		}
		v.FactAlerts = append(v.FactAlerts, FactAlert{
			FactID:   fact.ID,
			Label:    fact.Label,
			OldValue: old,
			NewValue: req.Value,
			At:       nowISO(),
		})
		affected = append(affected, v.ID)
	}
	if err := sv.st.saveLocked(); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSONResp(w, 200, map[string]any{
		"fact":            fact,
		"affectedVersions": affected,
	})
}

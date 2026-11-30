package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"strings"
)

var store *Store

func main() {
	var err error
	store, err = OpenStore("data/store.json")
	if err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/opportunities", handleList)
	mux.HandleFunc("GET /api/opportunities/{id}", handleDetail)
	mux.HandleFunc("POST /api/opportunities/{id}/stage", handleStage)
	mux.HandleFunc("POST /api/opportunities/{id}/signals", handleAddSignal)
	mux.HandleFunc("POST /api/signals/{id}/disposition", handleDisposition)
	mux.HandleFunc("GET /api/meta", handleMeta)
	mux.Handle("/", http.FileServer(http.Dir("static")))

	addr := ":8090"
	if v := os.Getenv("ADDR"); v != "" {
		addr = v
	}
	log.Printf("商机风险雷达已启动: http://localhost%s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, err error) {
	code := http.StatusBadRequest
	if errors.Is(err, ErrNotFound) {
		code = http.StatusNotFound
	}
	writeJSON(w, code, map[string]string{"error": err.Error()})
}

// OppSummary 列表项：商机 + 实时评估摘要
type OppSummary struct {
	Opportunity Opportunity `json:"opportunity"`
	Overall     string      `json:"overall"`
	HasConflict bool        `json:"hasConflict"`
	ActiveCount int         `json:"activeCount"`
}

func handleList(w http.ResponseWriter, r *http.Request) {
	data := store.snapshot()
	out := []OppSummary{}
	for _, opp := range data.Opportunities {
		sigs := signalsOf(data, opp.ID)
		a := assess(opp, sigs)
		active := 0
		for _, s := range sigs {
			if s.Status == SigActive {
				active++
			}
		}
		out = append(out, OppSummary{opp, a.Overall, a.HasConflict, active})
	}
	writeJSON(w, http.StatusOK, out)
}

// OppDetail 详情：商机 + 评估 + 时间线信号 + 处置记录
type OppDetail struct {
	Opportunity  Opportunity   `json:"opportunity"`
	Assessment   Assessment    `json:"assessment"`
	Signals      []Signal      `json:"signals"`
	Dispositions []Disposition `json:"dispositions"`
}

func handleDetail(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	data := store.snapshot()
	var opp *Opportunity
	for i := range data.Opportunities {
		if data.Opportunities[i].ID == id {
			opp = &data.Opportunities[i]
			break
		}
	}
	if opp == nil {
		writeErr(w, ErrNotFound)
		return
	}
	sigs := signalsOf(data, id)
	writeJSON(w, http.StatusOK, OppDetail{
		Opportunity:  *opp,
		Assessment:   assess(*opp, sigs),
		Signals:      sigs,
		Dispositions: dispositionsOf(data, id),
	})
}

func handleStage(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Stage string `json:"stage"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Stage) == "" {
		writeErr(w, errors.New("请求体需包含 stage 字段"))
		return
	}
	opp, regressed, err := store.ChangeStage(id, req.Stage)
	if err != nil {
		writeErr(w, err)
		return
	}
	// 阶段变化后重新计算评估
	data := store.snapshot()
	sigs := signalsOf(data, id)
	writeJSON(w, http.StatusOK, map[string]any{
		"opportunity":     opp,
		"regressedSignal": regressed,
		"assessment":      assess(opp, sigs),
	})
}

func handleAddSignal(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var sig Signal
	if err := json.NewDecoder(r.Body).Decode(&sig); err != nil {
		writeErr(w, errors.New("请求体不是合法 JSON"))
		return
	}
	if DimensionNames[sig.Type] == "" {
		writeErr(w, errors.New("未知信号类型: "+sig.Type))
		return
	}
	sig.OppID = id
	saved, err := store.AddSignal(sig)
	if err != nil {
		writeErr(w, err)
		return
	}
	data := store.snapshot()
	sigs := signalsOf(data, id)
	var opp Opportunity
	for _, o := range data.Opportunities {
		if o.ID == id {
			opp = o
		}
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"signal":     saved,
		"assessment": assess(opp, sigs),
	})
}

func handleDisposition(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Action string `json:"action"`
		Note   string `json:"note"`
		By     string `json:"by"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, errors.New("请求体不是合法 JSON"))
		return
	}
	d, err := store.AddDisposition(id, req.Action, req.Note, req.By)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, d)
}

func handleMeta(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"stages":     StageOrder,
		"dimensions": DimensionNames,
		"levels":     LevelNames,
	})
}

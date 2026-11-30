package httpapi

import (
	"net/http"

	"leadscore/internal/domain"
	"leadscore/internal/service"
)

func (s *Server) listLeads(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.ListLeads())
}

func (s *Server) getLead(w http.ResponseWriter, r *http.Request) {
	lead, err := s.svc.GetLead(r.PathValue("id"))
	if err != nil {
		writeErr(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, lead)
}

func (s *Server) createLead(w http.ResponseWriter, r *http.Request) {
	var in service.CreateInput
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体解析失败: "+err.Error())
		return
	}
	if in.Company == "" {
		writeErr(w, http.StatusBadRequest, "公司名称必填")
		return
	}
	lead, err := s.svc.Create(in)
	if err != nil {
		writeErr(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, lead)
}

func (s *Server) updateLead(w http.ResponseWriter, r *http.Request) {
	var in service.UpdateInput
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体解析失败: "+err.Error())
		return
	}
	lead, err := s.svc.Update(r.PathValue("id"), in)
	if err != nil {
		writeErr(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, lead)
}

func (s *Server) rescore(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Operator string `json:"operator"`
	}
	_ = decode(r, &body)
	lead, err := s.svc.Rescore(r.PathValue("id"), body.Operator)
	if err != nil {
		writeErr(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, lead)
}

func (s *Server) manualScore(w http.ResponseWriter, r *http.Request) {
	var in service.ManualInput
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体解析失败: "+err.Error())
		return
	}
	lead, err := s.svc.ManualScore(r.PathValue("id"), in)
	if err != nil {
		writeErr(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, lead)
}

func (s *Server) unfreeze(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Operator string `json:"operator"`
	}
	_ = decode(r, &body)
	lead, err := s.svc.Unfreeze(r.PathValue("id"), body.Operator)
	if err != nil {
		writeErr(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, lead)
}

func (s *Server) duplicates(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.FindDuplicates())
}

func (s *Server) merge(w http.ResponseWriter, r *http.Request) {
	var in service.MergeInput
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体解析失败: "+err.Error())
		return
	}
	rec, err := s.svc.Merge(in)
	if err != nil {
		writeErr(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, rec)
}

func (s *Server) listMerges(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.ListMerges())
}

func (s *Server) undoMerge(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Operator string `json:"operator"`
	}
	_ = decode(r, &body)
	rec, err := s.svc.UndoMerge(r.PathValue("id"), body.Operator)
	if err != nil {
		writeErr(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (s *Server) getConfig(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.GetConfig())
}

func (s *Server) setConfig(w http.ResponseWriter, r *http.Request) {
	var cfg domain.Config
	if err := decode(r, &cfg); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体解析失败: "+err.Error())
		return
	}
	cfg, err := s.svc.SetConfig(cfg)
	if err != nil {
		writeErr(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

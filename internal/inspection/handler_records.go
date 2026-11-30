package inspection

import "net/http"

func (s *Server) handleListRecords(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.Store.List())
}

func (s *Server) handleSubmit(w http.ResponseWriter, r *http.Request) {
	var req SubmitRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if blank(req.ClientID) {
		writeError(w, http.StatusBadRequest, "缺少 clientId")
		return
	}
	if !validateCheckpoint(s, req.Checkpoint) {
		writeError(w, http.StatusBadRequest, "未知的检查点: "+req.Checkpoint)
		return
	}
	if !validateOption(s, req.Checkpoint, req.Result) {
		writeError(w, http.StatusBadRequest, "检查点 "+req.Checkpoint+" 不允许的选项: "+req.Result)
		return
	}
	if req.Photos == nil {
		req.Photos = []Photo{}
	}

	rec, duplicated, err := s.Store.Submit(req)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "持久化失败: "+err.Error())
		return
	}
	status := http.StatusCreated
	if duplicated {
		// 幂等：相同 clientId 的重复提交直接返回既有记录。
		status = http.StatusOK
	}
	writeJSON(w, status, SubmitResponse{
		ServerID:    rec.ServerID,
		ClientID:    rec.ClientID,
		SubmittedAt: rec.SubmittedAt,
	})
}

func (s *Server) handleAnalyze(w http.ResponseWriter, r *http.Request) {
	var req AnalysisRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if blank(req.DataURL) {
		writeError(w, http.StatusBadRequest, "缺少图片数据")
		return
	}
	forceFail := ShouldForceFail(r.Header.Get("X-Mock-Fail"))
	resp, err := AnalyzePhoto(req, forceFail)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

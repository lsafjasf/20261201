package inspection

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func testServer(t *testing.T) *Server {
	t.Helper()
	store, err := NewStore(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	cps := []Checkpoint{{
		ID: "cp-1", Name: "测试点", Options: []string{"正常", "异常"},
	}}
	return NewServer(store, cps, t.TempDir())
}

func postJSON(t *testing.T, h http.Handler, path string, body any, header http.Header) *httptest.ResponseRecorder {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	for k, vs := range header {
		req.Header[k] = vs
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestSubmitIdempotent(t *testing.T) {
	srv := testServer(t)
	req := SubmitRequest{
		ClientID:   "client-abc",
		Checkpoint: "cp-1",
		Result:     "正常",
		Note:       "一切良好",
		CreatedAt:  "2026-12-01T00:00:00Z",
	}

	first := postJSON(t, srv.Mux, "/api/records", req, nil)
	if first.Code != http.StatusCreated {
		t.Fatalf("first submit = %d, body=%s", first.Code, first.Body.String())
	}
	second := postJSON(t, srv.Mux, "/api/records", req, nil)
	if second.Code != http.StatusOK {
		t.Fatalf("duplicate submit = %d, want 200", second.Code)
	}

	records := srv.Store.List()
	if len(records) != 1 {
		t.Fatalf("records = %d, want 1 (重复提交只允许一条)", len(records))
	}
	var resp SubmitResponse
	if err := json.Unmarshal(second.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.ServerID != 1 || resp.ClientID != "client-abc" {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestSubmitRejectsBadOption(t *testing.T) {
	srv := testServer(t)
	req := SubmitRequest{ClientID: "c1", Checkpoint: "cp-1", Result: "不存在"}
	rec := postJSON(t, srv.Mux, "/api/records", req, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("code = %d, want 400", rec.Code)
	}
}

func TestAnalyzeMockDeterministic(t *testing.T) {
	srv := testServer(t)
	body := AnalysisRequest{MimeType: "image/png", DataURL: "iVBOR-test"}

	ok := postJSON(t, srv.Mux, "/api/analyze", body, nil)
	if ok.Code != http.StatusOK {
		t.Fatalf("analyze = %d, body=%s", ok.Code, ok.Body.String())
	}
	var first AnalysisResponse
	if err := json.Unmarshal(ok.Body.Bytes(), &first); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if first.Model != MockModelName || first.Analysis == "" {
		t.Fatalf("unexpected analysis: %+v", first)
	}

	failHeader := http.Header{"X-Mock-Fail": []string{"fail"}}
	failed := postJSON(t, srv.Mux, "/api/analyze", body, failHeader)
	if failed.Code != http.StatusServiceUnavailable {
		t.Fatalf("forced fail = %d, want 503", failed.Code)
	}
}

package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"resumereview/internal/model"
	"resumereview/internal/service"
	"resumereview/internal/store"
)

const resumeV1 = "姓名: 李四\n邮箱: li@example.com\n技能: Go\n"
const resumeV2 = "姓名: 李四\n邮箱: li2@example.com\n技能: Go, Rust\n"

func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	srv, err := New(service.New(st), st)
	if err != nil {
		t.Fatal(err)
	}
	return srv.Handler()
}

func postJSON(t *testing.T, h http.Handler, path string, body any) (int, map[string]any) {
	t.Helper()
	data, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestEndToEndUploadDecideAndConflict409(t *testing.T) {
	h := newTestServer(t)

	code, created := postJSON(t, h, "/api/candidates", map[string]string{
		"raw_content": resumeV1, "source": "v1.txt",
	})
	if code != http.StatusCreated {
		t.Fatalf("创建状态码 = %d body=%v", code, created)
	}
	id, _ := created["id"].(string)

	code, updated := postJSON(t, h, "/api/candidates/"+id+"/versions", map[string]string{
		"raw_content": resumeV2, "source": "v2.txt",
	})
	if code != http.StatusOK {
		t.Fatalf("上传状态码 = %d body=%v", code, updated)
	}
	fields, _ := updated["fields"].(map[string]any)
	email, _ := fields["email"].(map[string]any)
	rev := int(email["rev"].(float64))

	code, _ = postJSON(t, h, "/api/candidates/"+id+"/decisions", map[string]any{
		"field": "email", "action": model.ActionAccept,
		"reviewer": "reviewer-a", "expected_rev": rev,
	})
	if code != http.StatusOK {
		t.Fatalf("首次决策应成功, 状态码 = %d", code)
	}

	// 旧 rev 的并发决策必须得到 409 和冲突详情。
	code, conflictResp := postJSON(t, h, "/api/candidates/"+id+"/decisions", map[string]any{
		"field": "email", "action": model.ActionReject,
		"reviewer": "reviewer-b", "expected_rev": rev,
	})
	if code != http.StatusConflict {
		t.Fatalf("并发决策应返回 409, 实际 %d", code)
	}
	if _, ok := conflictResp["conflict"]; !ok {
		t.Fatalf("409 响应缺少 conflict 详情: %v", conflictResp)
	}

	// 回退接口也应走通并留下审计。
	var c model.Candidate
	raw, _ := json.Marshal(updated)
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	var initEvent string
	for _, ev := range c.Audit {
		if ev.Field == "email" && ev.Action == model.ActionInit {
			initEvent = ev.ID
		}
	}
	code, rb := postJSON(t, h, "/api/candidates/"+id+"/rollback", map[string]string{
		"field": "email", "event_id": initEvent, "reviewer": "reviewer-b",
	})
	if code != http.StatusOK {
		t.Fatalf("回退状态码 = %d body=%v", code, rb)
	}
	audit, _ := rb["audit"].([]any)
	last, _ := audit[len(audit)-1].(map[string]any)
	if last["action"] != model.ActionRollback {
		t.Fatalf("最后一条审计应为 rollback, 实际 %v", last["action"])
	}
}

func TestUnknownCandidateAndBadInput(t *testing.T) {
	h := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/api/candidates/missing", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("未知候选人应 404, 实际 %d", rec.Code)
	}

	code, body := postJSON(t, h, "/api/candidates", map[string]string{
		"raw_content": "邮箱: no-name@example.com\n",
	})
	if code != http.StatusBadRequest || body["error"] == "" {
		t.Fatalf("无效简历应 400 并带错误信息, 实际 %d %v", code, body)
	}
}

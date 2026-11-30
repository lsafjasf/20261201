package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"followup/internal/engine"
	"followup/internal/models"
	"followup/internal/seed"
	"followup/internal/store"
)

func newTestServer(t *testing.T, clock time.Time, mutate func(*models.StoreData) error) (*httptest.Server, *store.Store) {
	t.Helper()
	storage, err := store.Open(t.TempDir(), seed.MustLoad())
	if err != nil {
		t.Fatal(err)
	}
	if mutate != nil {
		if err := storage.Mutate(mutate); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New(storage).WithClock(func() time.Time { return clock })
	mux := New(storage, eng).Handler(http.NewServeMux())
	return httptest.NewServer(mux), storage
}

func clock() time.Time {
	return time.Date(2026, 12, 1, 9, 0, 0, 0, time.FixedZone("CST", 8*3600))
}

func TestGenerateEndpointAndNoSlotConflict(t *testing.T) {
	// 把未来 3 个工作日的 9:00-18:00 全部占满，制造“无空档”场景。
	fullBlock := func(day int) models.CalendarEvent {
		loc := clock().Location()
		return models.CalendarEvent{
			ID:    "full",
			Title: "全天占用",
			Start: time.Date(2026, 12, day, 9, 0, 0, 0, loc),
			End:   time.Date(2026, 12, day, 18, 0, 0, 0, loc),
		}
	}
	server, _ := newTestServer(t, clock(), func(d *models.StoreData) error {
		d.CalendarEvents = []models.CalendarEvent{fullBlock(1), fullBlock(2), fullBlock(3)}
		return nil
	})
	defer server.Close()

	body := bytes.NewBufferString(`{"customerId":"cus-1"}`)
	res, err := http.Post(server.URL+"/api/suggestions/generate", "application/json", body)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("生成接口状态码异常: %d", res.StatusCode)
	}
	var suggestions []models.Suggestion
	if err := json.NewDecoder(res.Body).Decode(&suggestions); err != nil {
		t.Fatal(err)
	}
	if len(suggestions) == 0 {
		t.Fatal("应返回候选动作")
	}
	for _, sug := range suggestions {
		if !sug.Conflict {
			t.Fatalf("无空档时候选 %s 必须冲突", sug.ID)
		}
		hasNoSlot := false
		for _, reason := range sug.Conflicts {
			if reason != "" && contains(reason, "空档") {
				hasNoSlot = true
			}
		}
		if !hasNoSlot {
			t.Fatalf("候选 %s 未说明无空档原因: %v", sug.ID, sug.Conflicts)
		}
	}
}

func TestRevokeEndpointRejectsInProgressTask(t *testing.T) {
	server, _ := newTestServer(t, clock(), nil)
	defer server.Close()

	res, err := http.Post(
		server.URL+"/api/tasks/task-2/revoke",
		"application/json",
		bytes.NewBufferString(`{"reason":"测试撤销"}`),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("进行中任务撤销应返回 409，实际 %d", res.StatusCode)
	}
	var payload map[string]string
	if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if payload["error"] == "" {
		t.Fatal("冲突响应应包含可读错误信息")
	}
}

func contains(s, sub string) bool {
	return strings.Contains(s, sub)
}

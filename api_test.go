package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newTestAPI(t *testing.T) (*httptest.Server, *FileStore) {
	t.Helper()
	store, err := NewFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewFileStore() error = %v", err)
	}
	return httptest.NewServer(NewServer(store)), store
}

func doJSON(t *testing.T, client *http.Client, method, endpoint string, body any, wantStatus int, out any) []byte {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal request: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	request, err := http.NewRequest(method, endpoint, reader)
	if err != nil {
		t.Fatalf("NewRequest() error = %v", err)
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("request %s %s: %v", method, endpoint, err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	if response.StatusCode != wantStatus {
		t.Fatalf("status = %d, want %d, body = %s", response.StatusCode, wantStatus, raw)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			t.Fatalf("decode response: %v, body = %s", err, raw)
		}
	}
	return raw
}

func TestAPIPlanApplyUndoFlow(t *testing.T) {
	server, _ := newTestAPI(t)
	defer server.Close()
	client := server.Client()

	var list struct {
		Tables []TableSummary `json:"tables"`
	}
	doJSON(t, client, http.MethodGet, server.URL+"/api/tables", nil, http.StatusOK, &list)
	if len(list.Tables) != 1 {
		t.Fatalf("tables = %d, want seeded demo", len(list.Tables))
	}
	tableID := list.Tables[0].ID

	var planned PlanResult
	doJSON(t, client, http.MethodPost,
		server.URL+"/api/tables/"+tableID+"/plan",
		planRequest{Prompt: "按部门汇总销售额并增加占比列"},
		http.StatusOK,
		&planned,
	)
	if planned.Status != "ready" || planned.PlanID == "" || planned.Preview == nil {
		t.Fatalf("plan result = %+v", planned)
	}
	if planned.Preview.Rows[0][2] != "37.03%" {
		t.Fatalf("preview percent = %q", planned.Preview.Rows[0][2])
	}

	var applied struct {
		Table TableView `json:"table"`
	}
	doJSON(t, client, http.MethodPost,
		server.URL+"/api/tables/"+tableID+"/apply",
		planIDRequest{PlanID: planned.PlanID},
		http.StatusOK,
		&applied,
	)
	if applied.Table.Version != 2 || applied.Table.RowCount != 3 {
		t.Fatalf("applied table = v%d, %d rows", applied.Table.Version, applied.Table.RowCount)
	}
	if got := applied.Table.Columns; len(got) != 3 || got[2] != "占比" {
		t.Fatalf("applied columns = %#v", got)
	}
	if !applied.Table.CanUndo || len(applied.Table.History) != 2 {
		t.Fatalf("history/undo = %+v", applied.Table)
	}

	var fetched struct {
		Table TableView `json:"table"`
	}
	doJSON(t, client, http.MethodGet,
		server.URL+"/api/tables/"+tableID,
		nil,
		http.StatusOK,
		&fetched,
	)
	if fetched.Table.Rows[0][0] != "华东" || fetched.Table.Rows[0][1] != "25700.5" {
		t.Fatalf("persisted rows = %#v", fetched.Table.Rows)
	}

	var undone struct {
		Table TableView `json:"table"`
	}
	doJSON(t, client, http.MethodPost,
		server.URL+"/api/tables/"+tableID+"/undo",
		map[string]any{},
		http.StatusOK,
		&undone,
	)
	if undone.Table.Version != 1 || undone.Table.RowCount != 8 || undone.Table.CanUndo {
		t.Fatalf("undone table = %+v", undone.Table)
	}
	if len(undone.Table.Columns) != 4 || undone.Table.Columns[2] != "销售额" {
		t.Fatalf("undone columns = %#v", undone.Table.Columns)
	}

	var conflict ErrorResponse
	doJSON(t, client, http.MethodPost,
		server.URL+"/api/tables/"+tableID+"/undo",
		map[string]any{},
		http.StatusConflict,
		&conflict,
	)
	if conflict.Error.Code != "version_conflict" {
		t.Fatalf("error = %+v", conflict.Error)
	}
}

func TestAPIStopsPreviewForMissingColumn(t *testing.T) {
	server, _ := newTestAPI(t)
	defer server.Close()
	client := server.Client()

	var list struct {
		Tables []TableSummary `json:"tables"`
	}
	doJSON(t, client, http.MethodGet, server.URL+"/api/tables", nil, http.StatusOK, &list)
	tableID := list.Tables[0].ID

	var result PlanResult
	doJSON(t, client, http.MethodPost,
		server.URL+"/api/tables/"+tableID+"/plan",
		planRequest{Prompt: "按区域汇总销售额"},
		http.StatusOK,
		&result,
	)
	if result.Status != "invalid" || result.Preview != nil || result.PlanID != "" {
		t.Fatalf("result = %+v", result)
	}
	if len(result.Errors) != 1 || result.Errors[0].Code != "column_not_found" {
		t.Fatalf("errors = %+v", result.Errors)
	}
}

func TestAPIRejectsStalePreviewedPlan(t *testing.T) {
	server, _ := newTestAPI(t)
	defer server.Close()
	client := server.Client()

	var list struct {
		Tables []TableSummary `json:"tables"`
	}
	doJSON(t, client, http.MethodGet, server.URL+"/api/tables", nil, http.StatusOK, &list)
	tableID := list.Tables[0].ID

	planFor := func(prompt string) PlanResult {
		var result PlanResult
		doJSON(t, client, http.MethodPost,
			server.URL+"/api/tables/"+tableID+"/plan",
			planRequest{Prompt: prompt},
			http.StatusOK,
			&result,
		)
		if result.Status != "ready" {
			t.Fatalf("plan %q = %+v", prompt, result)
		}
		return result
	}
	first := planFor("按部门汇总销售额并增加占比列")
	stale := planFor("按员工汇总销售额")

	doJSON(t, client, http.MethodPost,
		server.URL+"/api/tables/"+tableID+"/apply",
		planIDRequest{PlanID: first.PlanID},
		http.StatusOK,
		nil,
	)
	var conflict ErrorResponse
	doJSON(t, client, http.MethodPost,
		server.URL+"/api/tables/"+tableID+"/apply",
		planIDRequest{PlanID: stale.PlanID},
		http.StatusConflict,
		&conflict,
	)
	if conflict.Error.Code != "version_conflict" {
		t.Fatalf("error = %+v", conflict.Error)
	}
}

func TestAPIUploadAndExport(t *testing.T) {
	server, _ := newTestAPI(t)
	defer server.Close()
	client := server.Client()

	var created struct {
		Table TableView `json:"table"`
	}
	doJSON(t, client, http.MethodPost,
		server.URL+"/api/tables",
		createTableRequest{
			Name: "季度预算",
			CSV:  "部门,预算\n研发,1200\n市场,800\n",
		},
		http.StatusCreated,
		&created,
	)
	if created.Table.Name != "季度预算" || created.Table.RowCount != 2 ||
		created.Table.Columns[0] != "部门" {
		t.Fatalf("created table = %+v", created.Table)
	}

	response, err := client.Get(server.URL + "/api/tables/" + created.Table.ID + "/export")
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(response.Body)
	if response.StatusCode != http.StatusOK ||
		!strings.Contains(string(raw), "研发,1200") {
		t.Fatalf("export status = %d, body = %s", response.StatusCode, raw)
	}
}

func TestFileStorePersistsJSONVersions(t *testing.T) {
	root := t.TempDir()
	store, err := NewFileStore(root)
	if err != nil {
		t.Fatalf("NewFileStore() error = %v", err)
	}
	tables, err := store.ListTables()
	if err != nil || len(tables) != 1 {
		t.Fatalf("ListTables() = %+v, %v", tables, err)
	}
	view, err := store.GetTable(tables[0].ID)
	if err != nil {
		t.Fatalf("GetTable() error = %v", err)
	}
	planned := (MockPlanner{}).Plan(
		Snapshot{Columns: view.Columns, Rows: view.Rows},
		"按部门汇总销售额并增加占比列",
		nil,
	)
	pending, err := store.SavePlan(view.ID, view.Version, planned.Plan, "按部门汇总销售额并增加占比列")
	if err != nil {
		t.Fatalf("SavePlan() error = %v", err)
	}
	if _, err := store.ApplyPlan(view.ID, pending.ID); err != nil {
		t.Fatalf("ApplyPlan() error = %v", err)
	}

	reopened, err := NewFileStore(root)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	persisted, err := reopened.GetTable(view.ID)
	if err != nil {
		t.Fatalf("persisted GetTable() error = %v", err)
	}
	if persisted.Version != 2 || persisted.RowCount != 3 || !persisted.CanUndo {
		t.Fatalf("persisted = %+v", persisted)
	}
}

package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"inbox/internal/archive"
	"inbox/internal/model"
	"inbox/internal/service"
	"inbox/internal/store"
)

func newTestServer(t *testing.T) (http.Handler, string) {
	t.Helper()
	root := t.TempDir()
	st, err := store.Open(filepath.Join(root, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	svc := service.New(st, archive.NewFS(root))
	return New(svc, root), root
}

func do(t *testing.T, h http.Handler, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var decoded map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &decoded)
	return rec.Code, decoded
}

func TestAPIIngestBatchRunAndRollback(t *testing.T) {
	h, _ := newTestServer(t)

	status, doc := do(t, h, http.MethodPost, "/api/documents",
		map[string]string{"name": "invoice-1.pdf", "body": "invoice payment billing urgent"})
	if status != http.StatusCreated {
		t.Fatalf("ingest status = %d, body=%v", status, doc)
	}
	docID, _ := doc["id"].(string)

	status, batch := do(t, h, http.MethodPost, "/api/batches",
		map[string][]string{"documentIds": {docID}})
	if status != http.StatusCreated {
		t.Fatalf("create batch status = %d, body=%v", status, batch)
	}
	batchID, _ := batch["id"].(string)
	if batchID != "BATCH-000001" {
		t.Fatalf("batch id = %q", batchID)
	}

	status, run := do(t, h, http.MethodPost, "/api/batches/"+batchID+"/run", nil)
	if status != http.StatusOK || run["status"] != model.BatchCompleted {
		t.Fatalf("run status=%d body=%v", status, run)
	}

	status, rolled := do(t, h, http.MethodPost, "/api/batches/"+batchID+"/rollback", nil)
	if status != http.StatusOK || rolled["status"] != model.BatchRolledBack {
		t.Fatalf("rollback status=%d body=%v", status, rolled)
	}

	// Closed batch cannot be re-run.
	status, _ = do(t, h, http.MethodPost, "/api/batches/"+batchID+"/run", nil)
	if status != http.StatusConflict {
		t.Fatalf("retry closed batch status = %d, want 409", status)
	}

	// Unknown batch maps to 404.
	status, _ = do(t, h, http.MethodGet, "/api/batches/BATCH-999999", nil)
	if status != http.StatusNotFound {
		t.Fatalf("missing batch status = %d, want 404", status)
	}
}

func TestAPIValidationErrors(t *testing.T) {
	h, _ := newTestServer(t)

	if status, _ := do(t, h, http.MethodPost, "/api/documents",
		map[string]string{"name": "", "body": "x"}); status != http.StatusBadRequest {
		t.Fatalf("empty name status = %d, want 400", status)
	}

	if status, _ := do(t, h, http.MethodPost, "/api/batches",
		map[string][]string{"documentIds": {"DOC-000099"}}); status != http.StatusBadRequest {
		t.Fatalf("unknown document status = %d, want 400", status)
	}
}

package main

import "testing"

func newTestServer(t *testing.T) *Server {
	t.Helper()
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return &Server{store: store}
}

func lowSurvey(customerID string, score int, comment string) Survey {
	return Survey{CustomerID: customerID, CustomerName: customerID, Score: score, Comment: comment}
}

func TestFollowUpDedupMergeReopen(t *testing.T) {
	srv := newTestServer(t)

	_, result, err := srv.applyFollowUp(lowSurvey("C1", 3, "服务态度差"), "李四")
	if err != nil || result != "created" {
		t.Fatalf("first: result=%s err=%v", result, err)
	}

	task, result, err := srv.applyFollowUp(lowSurvey("C1", 2, "物流延迟"), "")
	if err != nil || result != "merged" {
		t.Fatalf("second: result=%s err=%v", result, err)
	}
	if len(srv.store.Tasks) != 1 {
		t.Fatalf("duplicate feedback created extra task: %d", len(srv.store.Tasks))
	}
	if len(task.FeedbackIDs) != 2 {
		t.Fatalf("feedback rounds not merged: %v", task.FeedbackIDs)
	}

	task.Status = "closed"
	task2, result, err := srv.applyFollowUp(lowSurvey("C1", 1, "质量问题"), "")
	if err != nil || result != "reopened" {
		t.Fatalf("third: result=%s err=%v", result, err)
	}
	if task2.Status != "open" || task2.ReopenCount != 1 {
		t.Fatalf("reopen state wrong: %+v", task2)
	}
	if len(srv.store.Tasks) != 1 {
		t.Fatalf("reopen created extra task: %d", len(srv.store.Tasks))
	}
}

func TestFollowUpSeparateCustomers(t *testing.T) {
	srv := newTestServer(t)
	srv.applyFollowUp(lowSurvey("C1", 3, "服务差"), "")
	srv.applyFollowUp(lowSurvey("C2", 3, "服务差"), "")
	if len(srv.store.Tasks) != 2 {
		t.Fatalf("different customers should have separate tasks: %d", len(srv.store.Tasks))
	}
}

func TestExtract(t *testing.T) {
	ext := Extract("物流延迟，服务态度差。客服承诺会尽快处理，联系电话13800001111")
	if len(ext.Reasons) < 2 {
		t.Fatalf("reasons: %v", ext.Reasons)
	}
	if ext.LastContact != "电话 13800001111" {
		t.Fatalf("last contact: %s", ext.LastContact)
	}
	if len(ext.Commitments) == 0 {
		t.Fatal("commitments empty")
	}
	if len(ext.Actions) == 0 {
		t.Fatal("actions empty")
	}
}

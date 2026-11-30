package store

import (
	"errors"
	"path/filepath"
	"testing"

	"feedbackbench/internal/mockmodel"
	"feedbackbench/internal/model"
)

func sampleFeedback() []model.RawFeedback {
	return []model.RawFeedback{
		{Content: "登录收不到验证码，登不上", Source: "工单"},
		{Content: "账号认证失败，密码没错", Source: "工单"},
		{Content: "自动续费扣费了，申请退款", Source: "评论"},
		{Content: "新版本卡顿还闪退，很差", Source: "评论"},
		{Content: "深色模式很好看，非常满意", Source: "评论"},
		{Content: "希望增加离线模式", Source: "问卷"},
	}
}

func findCluster(st *Store, key string) *model.ClusterView {
	state := st.Snapshot()
	for _, cluster := range state.Clusters {
		if cluster.TopicKey == key {
			return cluster
		}
	}
	return nil
}

func TestImportGroupsAndStats(t *testing.T) {
	st, err := New(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	imported, err := st.Import(sampleFeedback())
	if err != nil {
		t.Fatalf("Import: %v", err)
	}
	if imported != 6 {
		t.Fatalf("imported = %d, want 6", imported)
	}

	state := st.Snapshot()
	if state.Total != 6 {
		t.Fatalf("total = %d, want 6", state.Total)
	}
	if len(state.Clusters) != 5 {
		t.Fatalf("cluster count = %d, want 5 (login/payment/performance/ui/other)", len(state.Clusters))
	}

	login := findCluster(st, "login")
	if login == nil || login.Count != 2 {
		t.Fatalf("login cluster = %+v, want count 2", login)
	}
	if login.Percent != 33.3 {
		t.Fatalf("login percent = %v, want 33.3", login.Percent)
	}
	if login.Representative == "" {
		t.Fatal("代表原话不应为空")
	}
	if login.Sentiment.Negative != 2 {
		t.Fatalf("login negative = %d, want 2", login.Sentiment.Negative)
	}

	ui := findCluster(st, "ui")
	if ui == nil || ui.Sentiment.Positive != 1 || ui.Sentiment.Label != mockmodel.SentimentPositive {
		t.Fatalf("ui cluster sentiment = %+v", ui)
	}

	other := findCluster(st, "other")
	if other == nil || other.Name != "其他问题" {
		t.Fatalf("other cluster = %+v", other)
	}
}

func TestImportReusesTopicCluster(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	st, err := New(dir)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if _, err := st.Import([]model.RawFeedback{{Content: "登录验证码收不到"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Import([]model.RawFeedback{{Content: "账号密码登不上"}}); err != nil {
		t.Fatal(err)
	}
	login := findCluster(st, "login")
	if login == nil || login.Count != 2 {
		t.Fatalf("login count = %+v, want 2 in one cluster", login)
	}

	reloaded, err := New(dir)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if reloaded.Snapshot().Total != 2 {
		t.Fatal("重新加载后数据丢失，JSON 持久化失败")
	}
}

func TestRenameIgnoreMergeReset(t *testing.T) {
	st, err := New(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if _, err := st.Import(sampleFeedback()); err != nil {
		t.Fatal(err)
	}

	login := findCluster(st, "login")
	payment := findCluster(st, "payment")

	if err := st.Rename(login.ID, " 登录问题专项 "); err != nil {
		t.Fatalf("Rename: %v", err)
	}
	if got := findCluster(st, "login"); got == nil || got.Name != "登录问题专项" {
		t.Fatalf("rename result = %+v", got)
	}

	if err := st.Ignore(payment.ID, true); err != nil {
		t.Fatalf("Ignore: %v", err)
	}
	if st.Snapshot().IgnoredCount != 1 {
		t.Fatalf("ignored count = %d, want 1", st.Snapshot().IgnoredCount)
	}

	if err := st.Merge(login.ID, payment.ID); err != nil {
		t.Fatalf("Merge: %v", err)
	}
	merged := findCluster(st, "login")
	if merged == nil || merged.Count != 3 {
		t.Fatalf("merged cluster = %+v, want count 3", merged)
	}
	if findCluster(st, "payment") != nil {
		t.Fatal("合并后源主题应被删除")
	}

	if err := st.Reset(); err != nil {
		t.Fatalf("Reset: %v", err)
	}
	if state := st.Snapshot(); state.Total != 0 || len(state.Clusters) != 0 {
		t.Fatalf("reset 后状态未清空: %+v", state)
	}
}

func TestErrors(t *testing.T) {
	st, err := New(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if _, err := st.Import([]model.RawFeedback{{Content: "   "}}); !errors.Is(err, ErrEmptyContent) {
		t.Fatalf("empty content err = %v, want ErrEmptyContent", err)
	}
	if err := st.Rename("missing", "x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("rename missing err = %v, want ErrNotFound", err)
	}
	if _, err := st.Import(sampleFeedback()[:1]); err != nil {
		t.Fatal(err)
	}
	login := findCluster(st, "login")
	if err := st.Merge(login.ID, login.ID); err == nil {
		t.Fatal("合并到自身应报错")
	}
}

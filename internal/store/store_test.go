package store

import (
	"path/filepath"
	"testing"

	"leadscore/internal/domain"
)

func TestPersistAndReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "leads.json")
	st, err := Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	err = st.Write(func(db *domain.DB) error {
		db.SeqLead++
		db.Leads = append(db.Leads, &domain.Lead{ID: "L-0001", Company: "持久化公司", Status: domain.StatusActive})
		db.Config.DriftThreshold = 22
		return nil
	})
	if err != nil {
		t.Fatalf("write: %v", err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	reopened.Read(func(db *domain.DB) {
		if len(db.Leads) != 1 || db.Leads[0].Company != "持久化公司" {
			t.Fatalf("重开后数据不一致: %+v", db.Leads)
		}
		if db.Config.DriftThreshold != 22 {
			t.Fatalf("配置未持久化，got %d", db.Config.DriftThreshold)
		}
	})
}

func TestDefaultThreshold(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "leads.json"))
	if err != nil {
		t.Fatal(err)
	}
	st.Read(func(db *domain.DB) {
		if db.Config.DriftThreshold != 15 {
			t.Fatalf("默认漂移阈值应为 15，got %d", db.Config.DriftThreshold)
		}
	})
}

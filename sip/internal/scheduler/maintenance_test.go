package scheduler

import (
	"path/filepath"
	"testing"
	"time"

	"sip/internal/store"
)

func TestMaintenanceRunOnce(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "sip.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	m := NewMaintenance(st, 30, 365, nil)
	now := time.Date(2026, 1, 1, 3, 30, 0, 0, time.UTC)

	rolled, ps, pr, err := m.RunOnce(now)
	if err != nil {
		t.Fatal(err)
	}
	if rolled < 0 || ps < 0 || pr < 0 {
		t.Fatalf("negative counts: %d %d %d", rolled, ps, pr)
	}
	// 同一天重复执行不应再次清理
	_, _, _, err = m.RunOnce(now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
}

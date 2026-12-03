package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"sip/internal/model"
)

// TestUpgradeFromV1 模拟旧库（仅 0001）升级到最新，验证数据保留与新列回填。
func TestUpgradeFromV1(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sip.db")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE schema_migrations (
        version INTEGER PRIMARY KEY, name TEXT NOT NULL, applied_at TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	raw, err := migrationsFS.ReadFile("migrations/0001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(raw)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO schema_migrations (version, name, applied_at) VALUES (1, '0001_init.sql', '2026-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}

	now := "2026-01-01T02:00:00Z"
	if _, err := db.Exec(`INSERT INTO runs (id, task_id, trigger, planned_at, started_at, status, overall)
        VALUES ('r1', 't1', 'cron', ?, ?, 'finished', 'warning')`, now, now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO run_hosts (run_id, host_id, status, error_code, error_msg, duration_ms)
        VALUES ('r1', 'h1', 'ok', '', '', 10)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO alerts (id, fingerprint, run_id, host_id, item_key, instance, rule_id,
        level, status, value, threshold, first_at, last_at, notify_error)
        VALUES ('a1', 'f1', 'r1', 'h1', 'cpu.usage', '', 'cpu.usage', 'warning', 'firing', 80, 'warning>=70', ?, ?, '')`,
		now, now); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	st, err := Open(path)
	if err != nil {
		t.Fatalf("upgrade open: %v", err)
	}
	defer st.Close()
	ctx := context.Background()

	if v, err := st.SchemaVersion(); err != nil || v != 5 {
		t.Fatalf("schema version = %d, err=%v", v, err)
	}

	a, err := st.FindAlertByFingerprint(ctx, "f1")
	if err != nil || a == nil {
		t.Fatalf("alert = %v err=%v", a, err)
	}
	if a.TaskID != "t1" {
		t.Fatalf("task_id backfill = %q", a.TaskID)
	}
	if a.Streak != 1 {
		t.Fatalf("streak backfill = %d", a.Streak)
	}

	hrs, err := st.ListHostRuns(ctx, "r1")
	if err != nil || len(hrs) != 1 {
		t.Fatalf("host runs = %#v err=%v", hrs, err)
	}
	if hrs[0].Health != model.HealthUnknown {
		t.Fatalf("health default = %q", hrs[0].Health)
	}

	run, err := st.GetRun(ctx, "r1")
	if err != nil || run == nil || run.TaskID != "t1" {
		t.Fatalf("run = %#v err=%v", run, err)
	}
}

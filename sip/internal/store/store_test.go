package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"sip/internal/model"
)

func TestMigrationAndRepos(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sip.db")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx := context.Background()

	if v, err := st.SchemaVersion(); err != nil || v != 5 {
		t.Fatalf("schema version = %d, err=%v", v, err)
	}

	hosts := []model.Host{{Name: "h1", Address: "127.0.0.1", Port: 22, OSFamily: model.OSLinux}}
	if err := st.UpsertHosts(ctx, hosts); err != nil {
		t.Fatal(err)
	}
	tasks := []model.Task{{ID: "t1", Name: "巡检", Interval: "5m", Items: []model.ItemKey{model.ItemCPUUsage}}}
	if err := st.UpsertTasks(ctx, tasks, nil); err != nil {
		t.Fatal(err)
	}

	run := model.Run{
		ID: "rpt_test", TaskID: "t1", Trigger: model.TriggerManual,
		PlannedAt: time.Now(), StartedAt: time.Now(), Status: model.RunRunning, HostTotal: 1,
	}
	if err := st.CreateRun(ctx, run); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateRun(ctx, run); err == nil {
		t.Fatal("duplicate (task_id, planned_at) should fail")
	}
	if err := st.UpsertHostRun(ctx, model.HostRun{RunID: run.ID, HostID: "h1", Status: "ok"}); err != nil {
		t.Fatal(err)
	}
	samples := []model.Sample{
		{Key: model.ItemCPUUsage, Value: 42, Unit: "percent", Status: model.SampleOK, CollectedAt: time.Now()},
		{Key: model.ItemDiskUsage, Instance: "/", Value: 61, Unit: "percent", Status: model.SampleOK, CollectedAt: time.Now()},
		{Key: model.ItemDiskUsage, Instance: "/data", Value: 82, Unit: "percent", Status: model.SampleOK, CollectedAt: time.Now()},
	}
	if err := st.BatchInsertSamples(ctx, run.ID, "h1", samples); err != nil {
		t.Fatal(err)
	}
	view, err := st.RunView(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Samples) != 3 {
		t.Fatalf("samples = %d, want 3 (instance must not overwrite)", len(view.Samples))
	}
	if len(view.HostRuns) != 1 {
		t.Fatalf("host runs = %d", len(view.HostRuns))
	}

	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	st2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	if v, _ := st2.SchemaVersion(); v != 5 {
		t.Fatalf("migration not idempotent: %d", v)
	}
}

func TestMarkInterrupted(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "sip.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	run := model.Run{ID: "rpt_run", TaskID: "t1", Trigger: model.TriggerCron,
		PlannedAt: time.Now(), StartedAt: time.Now(), Status: model.RunRunning}
	if err := st.CreateRun(ctx, run); err != nil {
		t.Fatal(err)
	}
	n, err := st.MarkInterrupted(ctx)
	if err != nil || n != 1 {
		t.Fatalf("marked = %d, err=%v", n, err)
	}
	got, _ := st.GetRun(ctx, run.ID)
	if got.Status != model.RunInterrupted {
		t.Fatalf("status = %s", got.Status)
	}
}

package store

import (
	"context"
	"testing"
	"time"

	"sip/internal/model"
)

func seedRunWithSample(t *testing.T, st *Store, runID string, finished time.Time, value float64) {
	t.Helper()
	ctx := context.Background()
	run := model.Run{
		ID: runID, TaskID: "t1", Trigger: model.TriggerCron,
		PlannedAt: finished, StartedAt: finished.Add(-time.Second), Status: model.RunRunning, HostTotal: 1,
	}
	if err := st.CreateRun(ctx, run); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertHostRun(ctx, model.HostRun{RunID: runID, HostID: "h1", Status: "ok", Health: model.HealthHealthy}); err != nil {
		t.Fatal(err)
	}
	if err := st.BatchInsertSamples(ctx, runID, "h1", []model.Sample{{
		Key: model.ItemCPUUsage, Value: value, Unit: "percent", Status: model.SampleOK, CollectedAt: finished,
	}}); err != nil {
		t.Fatal(err)
	}
	if err := st.MarkRunFinished(ctx, runID, model.HealthHealthy, 1, 0, finished); err != nil {
		t.Fatal(err)
	}
}

func TestRollupHour(t *testing.T) {
	st, err := Open(t.TempDir() + "/sip.db")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()

	hour := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	seedRunWithSample(t, st, "r1", hour.Add(5*time.Minute), 20)
	seedRunWithSample(t, st, "r2", hour.Add(35*time.Minute), 40)

	if _, err := st.RollupHour(ctx, hour); err != nil {
		t.Fatal(err)
	}
	metrics, err := st.ListMetricHourly(ctx, "h1", hour, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(metrics) != 1 {
		t.Fatalf("metrics = %#v", metrics)
	}
	m := metrics[0]
	if m.N != 2 || m.Avg != 30 || m.Min != 20 || m.Max != 40 {
		t.Fatalf("metric = %#v", m)
	}

	// 幂等：重复 rollup 结果不变
	if _, err := st.RollupHour(ctx, hour); err != nil {
		t.Fatal(err)
	}
	metrics, _ = st.ListMetricHourly(ctx, "h1", hour, 10)
	if len(metrics) != 1 || metrics[0].N != 2 {
		t.Fatalf("rollup not idempotent: %#v", metrics)
	}
}

func TestRollupIgnoresBadSamples(t *testing.T) {
	st, err := Open(t.TempDir() + "/sip.db")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	hour := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	seedRunWithSample(t, st, "r1", hour.Add(5*time.Minute), 20)
	if err := st.BatchInsertSamples(ctx, "r1", "h1", []model.Sample{{
		Key: model.ItemDiskUsage, Instance: "/bad", Value: 99, Status: model.SampleBadData, CollectedAt: hour,
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.RollupHour(ctx, hour); err != nil {
		t.Fatal(err)
	}
	metrics, _ := st.ListMetricHourly(ctx, "h1", hour, 10)
	if len(metrics) != 1 || metrics[0].N != 1 || metrics[0].ItemKey != model.ItemCPUUsage {
		t.Fatalf("bad sample should be ignored: %#v", metrics)
	}
}

func TestPurgeAndHealthCounts(t *testing.T) {
	st, err := Open(t.TempDir() + "/sip.db")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	now := time.Date(2026, 1, 1, 4, 0, 0, 0, time.UTC)

	seedRunWithSample(t, st, "old", now.AddDate(0, 0, -40), 10)
	seedRunWithSample(t, st, "new", now.Add(-time.Hour), 20)

	n, err := st.PurgeSamplesBefore(ctx, now.AddDate(0, 0, -30))
	if err != nil || n != 1 {
		t.Fatalf("purge samples n=%d err=%v", n, err)
	}
	counts, err := st.LatestHealthCounts(ctx)
	if err != nil || counts[model.HealthHealthy] != 1 {
		t.Fatalf("counts = %#v err=%v", counts, err)
	}
	if n, err := st.PurgeRollupsBefore(ctx, now); err != nil || n != 0 {
		t.Fatalf("purge rollups n=%d err=%v", n, err)
	}
}

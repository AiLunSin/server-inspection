package engine

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"sip/internal/analyze"
	"sip/internal/analyze/linux"
	"sip/internal/collector"
	"sip/internal/config"
	"sip/internal/model"
	"sip/internal/store"
)

type fakeCollector struct {
	err error
}

func (fakeCollector) Name() string { return "fake" }

func (fakeCollector) Probe(context.Context, model.Host) (model.HostInfo, error) {
	return model.HostInfo{Family: model.OSLinux}, nil
}

func (f fakeCollector) Collect(context.Context, model.Host, []model.ItemKey) (collector.CollectResult, error) {
	if f.err != nil {
		return collector.CollectResult{}, f.err
	}
	return collector.CollectResult{Sections: map[string]string{
		"proc.stat.1": "cpu  100 0 100 800 0 0 0 0 0 0",
		"proc.stat.2": "cpu  150 0 150 900 0 0 0 0 0 0",
		"clock":       "100",
	}}, nil
}

func testLoaded() *config.Loaded {
	host := model.Host{Name: "h1", Address: "127.0.0.1", OSFamily: model.OSLinux}
	task := model.Task{
		ID: "t1", Name: "巡检", Interval: "5m", Targets: []string{"h1"},
		Items:      []model.ItemKey{model.ItemCPUUsage},
		Thresholds: map[model.ItemKey]model.Threshold{model.ItemCPUUsage: {Warning: 70, Critical: 90}},
	}
	cfg := model.Config{Hosts: []model.Host{host}, Tasks: []model.Task{task}}
	return &config.Loaded{
		Config: cfg,
		Index: config.Index{
			HostByName: map[string]model.Host{"h1": host},
			TaskByID:   map[string]model.Task{"t1": task},
		},
	}
}

func newEngine(t *testing.T, col collector.Collector) (*Engine, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "sip.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	reg := analyze.NewRegistry()
	reg.Register(linux.NewParser())
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(st, testLoaded(), reg, col, log), st
}

func TestRunSingleProducesReport(t *testing.T) {
	eng, st := newEngine(t, fakeCollector{})
	runID, err := eng.Run(context.Background(), "t1", model.TriggerManual, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	view, err := st.RunView(context.Background(), runID)
	if err != nil {
		t.Fatal(err)
	}
	if view == nil {
		t.Fatal("report not found")
	}
	if view.Run.Status != model.RunFinished {
		t.Fatalf("status = %s", view.Run.Status)
	}
	if view.Run.HostOK != 1 || view.Run.HostFail != 0 {
		t.Fatalf("ok/fail = %d/%d", view.Run.HostOK, view.Run.HostFail)
	}
	if view.Run.Overall != model.HealthHealthy {
		t.Fatalf("overall = %s, want healthy", view.Run.Overall)
	}
	if len(view.Samples) != 1 || view.Samples[0].Key != model.ItemCPUUsage {
		t.Fatalf("samples = %#v", view.Samples)
	}
}

func TestRunCollectFailureIsolated(t *testing.T) {
	eng, st := newEngine(t, fakeCollector{err: model.ErrorForKind(model.KindTimeout, "boom")})
	runID, err := eng.Run(context.Background(), "t1", model.TriggerManual, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	view, _ := st.RunView(context.Background(), runID)
	if view.Run.HostFail != 1 || view.Run.HostOK != 0 {
		t.Fatalf("ok/fail = %d/%d", view.Run.HostOK, view.Run.HostFail)
	}
	if view.Run.Overall != model.HealthCritical {
		t.Fatalf("overall = %s, want critical", view.Run.Overall)
	}
	if len(view.HostRuns) != 1 || view.HostRuns[0].ErrorCode != model.CodeTimeout {
		t.Fatalf("host runs = %#v", view.HostRuns)
	}
}

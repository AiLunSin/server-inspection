package engine

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"sip/internal/analyze"
	"sip/internal/analyze/linux"
	"sip/internal/collector"
	"sip/internal/config"
	"sip/internal/model"
	"sip/internal/store"
)

func loadedWithHosts(n int, mutate func(*model.Config)) *config.Loaded {
	hosts := make([]model.Host, 0, n)
	idx := map[string]model.Host{}
	for i := 0; i < n; i++ {
		h := model.Host{Name: fmt.Sprintf("h%02d", i), Address: "127.0.0.1", OSFamily: model.OSLinux}
		hosts = append(hosts, h)
		idx[h.Name] = h
	}
	task := model.Task{
		ID: "t1", Name: "巡检", Interval: "5m",
		Items:      []model.ItemKey{model.ItemCPUUsage},
		Thresholds: map[model.ItemKey]model.Threshold{model.ItemCPUUsage: {Warning: 70, Critical: 90}},
	}
	cfg := model.Config{Hosts: hosts, Tasks: []model.Task{task}}
	cfg.Collect.Concurrency = 6
	cfg.Collect.HostBudget = model.Duration(2 * time.Second)
	cfg.Collect.Retry.Max = 0
	if mutate != nil {
		mutate(&cfg)
	}
	return &config.Loaded{
		Config: cfg,
		Index: config.Index{
			HostByName: idx,
			TaskByID:   map[string]model.Task{"t1": task},
		},
	}
}

func newEngineWith(t *testing.T, loaded *config.Loaded, col collector.Collector) (*Engine, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "sip.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	reg := analyze.NewRegistry()
	reg.Register(linux.NewParser())
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(st, loaded, reg, col, log), st
}

func goodResult() collector.CollectResult {
	return collector.CollectResult{Sections: map[string]string{
		"proc.stat.1": "cpu  100 0 100 800 0 0 0 0 0 0",
		"proc.stat.2": "cpu  150 0 150 900 0 0 0 0 0 0",
		"clock":       "100",
	}}
}

type flakyCollector struct {
	mu        sync.Mutex
	fail      map[string]error
	failTimes map[string]int
	err       error
	attempts  map[string]int
}

func (f *flakyCollector) Name() string { return "flaky" }

func (f *flakyCollector) Probe(context.Context, model.Host) (model.HostInfo, error) {
	return model.HostInfo{Family: model.OSLinux}, nil
}

func (f *flakyCollector) Collect(_ context.Context, h model.Host, _ []model.ItemKey) (collector.CollectResult, error) {
	f.mu.Lock()
	if f.attempts == nil {
		f.attempts = map[string]int{}
	}
	f.attempts[h.ID()]++
	if n := f.failTimes[h.ID()]; n > 0 {
		f.failTimes[h.ID()] = n - 1
		f.mu.Unlock()
		return collector.CollectResult{}, f.err
	}
	if err, ok := f.fail[h.ID()]; ok {
		f.mu.Unlock()
		return collector.CollectResult{}, err
	}
	f.mu.Unlock()
	return goodResult(), nil
}

func (f *flakyCollector) attemptsFor(hostID string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.attempts[hostID]
}

type panicCollector struct{}

func (panicCollector) Name() string { return "panic" }
func (panicCollector) Probe(context.Context, model.Host) (model.HostInfo, error) {
	return model.HostInfo{Family: model.OSLinux}, nil
}
func (panicCollector) Collect(context.Context, model.Host, []model.ItemKey) (collector.CollectResult, error) {
	panic("collector exploded")
}

func TestRunConcurrentIsolation(t *testing.T) {
	col := &flakyCollector{fail: map[string]error{"h07": model.ErrorForKind(model.KindUnreachable, "host down")}}
	eng, st := newEngineWith(t, loadedWithHosts(30, nil), col)
	runID, err := eng.Run(context.Background(), "t1", model.TriggerManual, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	view, err := st.RunView(context.Background(), runID)
	if err != nil {
		t.Fatal(err)
	}
	if view.Run.HostOK != 29 || view.Run.HostFail != 1 {
		t.Fatalf("ok/fail = %d/%d, want 29/1", view.Run.HostOK, view.Run.HostFail)
	}
	if view.Run.Overall != model.HealthCritical {
		t.Fatalf("overall = %s", view.Run.Overall)
	}
	for _, hr := range view.HostRuns {
		if hr.HostID == "h07" && hr.ErrorCode != model.CodeUnreachable {
			t.Fatalf("h07 code = %q", hr.ErrorCode)
		}
	}
}

func TestRunRetryNetworkOnly(t *testing.T) {
	col := &flakyCollector{
		failTimes: map[string]int{"h00": 2},
		err:       model.ErrorForKind(model.KindTimeout, "transient"),
	}
	loaded := loadedWithHosts(1, func(c *model.Config) {
		c.Collect.Retry.Max = 3
		c.Collect.Retry.Backoff = []model.Duration{model.Duration(time.Millisecond)}
	})
	eng, st := newEngineWith(t, loaded, col)
	runID, err := eng.Run(context.Background(), "t1", model.TriggerManual, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if got := col.attemptsFor("h00"); got != 3 {
		t.Fatalf("attempts = %d, want 3", got)
	}
	view, _ := st.RunView(context.Background(), runID)
	if view.Run.HostOK != 1 || view.Run.HostFail != 0 {
		t.Fatalf("ok/fail = %d/%d", view.Run.HostOK, view.Run.HostFail)
	}
}

func TestRunNoRetryOnAuth(t *testing.T) {
	col := &flakyCollector{
		failTimes: map[string]int{"h00": 5},
		err:       model.ErrorForKind(model.KindAuth, "bad key"),
	}
	loaded := loadedWithHosts(1, func(c *model.Config) {
		c.Collect.Retry.Max = 3
		c.Collect.Retry.Backoff = []model.Duration{model.Duration(time.Millisecond)}
	})
	eng, st := newEngineWith(t, loaded, col)
	runID, err := eng.Run(context.Background(), "t1", model.TriggerManual, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if got := col.attemptsFor("h00"); got != 1 {
		t.Fatalf("attempts = %d, want 1 (auth must not retry)", got)
	}
	view, _ := st.RunView(context.Background(), runID)
	if view.Run.HostFail != 1 {
		t.Fatalf("fail = %d", view.Run.HostFail)
	}
	if view.HostRuns[0].ErrorCode != model.CodeAuth {
		t.Fatalf("code = %q", view.HostRuns[0].ErrorCode)
	}
}

func TestRunHostPanicIsolated(t *testing.T) {
	eng, st := newEngineWith(t, loadedWithHosts(3, nil), panicCollector{})
	runID, err := eng.Run(context.Background(), "t1", model.TriggerManual, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	view, _ := st.RunView(context.Background(), runID)
	if view.Run.HostFail != 3 {
		t.Fatalf("fail = %d", view.Run.HostFail)
	}
	if view.Run.Overall != model.HealthCritical {
		t.Fatalf("overall = %s", view.Run.Overall)
	}
	for _, hr := range view.HostRuns {
		if hr.ErrorCode != model.CodeInternal {
			t.Fatalf("code = %q, want %s", hr.ErrorCode, model.CodeInternal)
		}
	}
}

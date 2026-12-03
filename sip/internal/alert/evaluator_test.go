package alert

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"sip/internal/model"
	"sip/internal/notify"
	"sip/internal/store"
)

type fakeSink struct {
	mu   sync.Mutex
	msgs []notify.Notification
}

func (f *fakeSink) Enqueue(n notify.Notification) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.msgs = append(f.msgs, n)
	return true
}

func (f *fakeSink) Messages() []notify.Notification {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]notify.Notification(nil), f.msgs...)
}

func newEvaluator(t *testing.T, sink Sink) (*Evaluator, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "sip.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return New(st, sink, 10*time.Minute, time.Hour, nil), st
}

func cpuTask(forN int) model.Task {
	return model.Task{
		ID: "t1", Name: "巡检", Interval: "5m",
		Items: []model.ItemKey{model.ItemCPUUsage},
		Thresholds: map[model.ItemKey]model.Threshold{
			model.ItemCPUUsage: {Warning: 70, Critical: 90, For: forN},
		},
	}
}

func cpuSamples(value float64, at time.Time) map[string][]model.Sample {
	return map[string][]model.Sample{
		"h1": {{Key: model.ItemCPUUsage, Value: value, Unit: "percent", Status: model.SampleOK, CollectedAt: at}},
	}
}

func mustAlert(t *testing.T, st *store.Store, hostID string) *model.Alert {
	t.Helper()
	a, err := st.FindAlertByFingerprint(context.Background(), Fingerprint(hostID, model.ItemCPUUsage, "", "cpu.usage"))
	if err != nil {
		t.Fatal(err)
	}
	if a == nil {
		t.Fatal("alert not found")
	}
	return a
}

func TestStateMachine(t *testing.T) {
	sink := &fakeSink{}
	eval, st := newEvaluator(t, sink)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	eval.SetNow(func() time.Time { return now })
	task := cpuTask(2)
	ctx := context.Background()

	// run1: 首次命中，未达 for → pending，不通知
	n, err := eval.Evaluate(ctx, task, "r1", cpuSamples(95, now))
	if err != nil || n != 0 {
		t.Fatalf("run1 n=%d err=%v", n, err)
	}
	a := mustAlert(t, st, "h1")
	if a.Status != model.AlertPending || a.Streak != 1 {
		t.Fatalf("run1 alert = %s streak=%d", a.Status, a.Streak)
	}

	// run2: 连续第 2 次 → firing，通知一次
	now = now.Add(time.Minute)
	n, err = eval.Evaluate(ctx, task, "r2", cpuSamples(95, now))
	if err != nil || n != 1 {
		t.Fatalf("run2 n=%d err=%v", n, err)
	}
	a = mustAlert(t, st, "h1")
	if a.Status != model.AlertFiring || a.Streak != 2 {
		t.Fatalf("run2 alert = %s streak=%d", a.Status, a.Streak)
	}
	if len(sink.Messages()) != 1 || sink.Messages()[0].Event != "firing" {
		t.Fatalf("messages = %#v", sink.Messages())
	}

	// run3: 抑制窗口内 → 不再通知
	now = now.Add(2 * time.Minute)
	n, _ = eval.Evaluate(ctx, task, "r3", cpuSamples(95, now))
	if n != 0 {
		t.Fatalf("run3 should be suppressed, n=%d", n)
	}

	// 超过 repeat 间隔 → repeat
	now = now.Add(2 * time.Hour)
	n, _ = eval.Evaluate(ctx, task, "r4", cpuSamples(95, now))
	if n != 1 || len(sink.Messages()) != 2 || sink.Messages()[1].Event != "repeat" {
		t.Fatalf("repeat n=%d messages=%#v", n, sink.Messages())
	}

	// ack 后恢复 → resolved 通知
	a = mustAlert(t, st, "h1")
	if err := st.AckAlert(ctx, a.ID, now); err != nil {
		t.Fatal(err)
	}
	now = now.Add(5 * time.Minute)
	n, _ = eval.Evaluate(ctx, task, "r5", cpuSamples(40, now))
	if n != 1 {
		t.Fatalf("resolve n=%d", n)
	}
	a = mustAlert(t, st, "h1")
	if a.Status != model.AlertResolved || a.ResolvedAt == nil {
		t.Fatalf("resolved alert = %#v", a)
	}
	if got := sink.Messages()[2]; got.Event != "resolved" || got.Status != string(model.AlertResolved) {
		t.Fatalf("resolve message = %#v", got)
	}
}

func TestBadDataNotificationOmitsValue(t *testing.T) {
	sink := &fakeSink{}
	eval, st := newEvaluator(t, sink)
	at := time.Now()
	eval.SetNow(func() time.Time { return at })
	task := cpuTask(0)
	samples := map[string][]model.Sample{"h1": {{
		Key: model.ItemCPUUsage, Value: 0, Status: model.SampleBadData, CollectedAt: at,
	}}}
	if _, err := eval.Evaluate(context.Background(), task, "r1", samples); err != nil {
		t.Fatal(err)
	}
	msgs := sink.Messages()
	if len(msgs) != 1 {
		t.Fatalf("messages = %#v", msgs)
	}
	m := msgs[0]
	if m.Value != nil {
		t.Fatalf("bad_data should omit value, got %v", *m.Value)
	}
	if m.SampleStatus != string(model.SampleBadData) {
		t.Fatalf("sample_status = %q", m.SampleStatus)
	}
	if m.Threshold != "" {
		t.Fatalf("bad_data should omit threshold, got %q", m.Threshold)
	}
	a := mustAlert(t, st, "h1")
	if a.SampleStatus != string(model.SampleBadData) {
		t.Fatalf("alert sample_status = %q", a.SampleStatus)
	}
}

func TestImmediateFiring(t *testing.T) {
	sink := &fakeSink{}
	eval, st := newEvaluator(t, sink)
	at := time.Now()
	_, err := eval.Evaluate(context.Background(), cpuTask(0), "r1", cpuSamples(95, at))
	if err != nil {
		t.Fatal(err)
	}
	a := mustAlert(t, st, "h1")
	if a.Status != model.AlertFiring || a.Streak != 1 {
		t.Fatalf("alert = %s streak=%d", a.Status, a.Streak)
	}
	if len(sink.Messages()) != 1 {
		t.Fatalf("messages = %d", len(sink.Messages()))
	}
}

func TestNoChannelRecordsError(t *testing.T) {
	eval, st := newEvaluator(t, nil)
	at := time.Now()
	n, err := eval.Evaluate(context.Background(), cpuTask(0), "r1", cpuSamples(95, at))
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("n = %d", n)
	}
	a := mustAlert(t, st, "h1")
	if a.NotifyError != model.CodeNotifyNoChannel {
		t.Fatalf("notify_error = %q", a.NotifyError)
	}
}

func TestInstanceIsolation(t *testing.T) {
	sink := &fakeSink{}
	eval, st := newEvaluator(t, sink)
	at := time.Now()
	task := model.Task{
		ID: "t1", Name: "巡检", Interval: "5m",
		Items: []model.ItemKey{model.ItemDiskUsage},
		Thresholds: map[model.ItemKey]model.Threshold{
			model.ItemDiskUsage: {Warning: 80, Critical: 90},
		},
	}
	samples := map[string][]model.Sample{
		"h1": {
			{Key: model.ItemDiskUsage, Instance: "/", Value: 95, Status: model.SampleOK, CollectedAt: at},
			{Key: model.ItemDiskUsage, Instance: "/data", Value: 40, Status: model.SampleOK, CollectedAt: at},
		},
	}
	n, err := eval.Evaluate(context.Background(), task, "r1", samples)
	if err != nil || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	alerts, _ := st.ListAlertsByTask(context.Background(), "t1")
	if len(alerts) != 1 || alerts[0].Instance != "/" {
		t.Fatalf("alerts = %#v", alerts)
	}
}

func TestFingerprintDistinct(t *testing.T) {
	a := Fingerprint("h1", model.ItemDiskUsage, "/", "disk.usage")
	b := Fingerprint("h1", model.ItemDiskUsage, "/data", "disk.usage")
	c := Fingerprint("h1", model.ItemDiskUsage, "/", "disk.usage")
	if a == b || a != c {
		t.Fatalf("fingerprints: %q %q %q", a, b, c)
	}
}
func TestFailedHostDoesNotResolve(t *testing.T) {
	sink := &fakeSink{}
	eval, st := newEvaluator(t, sink)
	at := time.Now()
	eval.SetNow(func() time.Time { return at })
	task := cpuTask(0)
	ctx := context.Background()

	if _, err := eval.Evaluate(ctx, task, "r1", cpuSamples(95, at)); err != nil {
		t.Fatal(err)
	}
	// 本轮该主机采集失败：samplesByHost 为空，不应判定恢复。
	if _, err := eval.Evaluate(ctx, task, "r2", map[string][]model.Sample{}); err != nil {
		t.Fatal(err)
	}
	a := mustAlert(t, st, "h1")
	if a.Status == model.AlertResolved {
		t.Fatalf("failed host should keep alert, got %s", a.Status)
	}
}

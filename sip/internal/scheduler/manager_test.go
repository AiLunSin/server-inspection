package scheduler

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"sip/internal/model"
)

type fakeExec struct {
	mu      sync.Mutex
	starts  int
	missed  []time.Time
	started chan struct{}
	release chan struct{}
}

func (f *fakeExec) Run(ctx context.Context, _ string, _ model.Trigger, _ time.Time) (string, error) {
	f.mu.Lock()
	f.starts++
	f.mu.Unlock()
	select {
	case f.started <- struct{}{}:
	default:
	}
	select {
	case <-f.release:
	case <-ctx.Done():
	}
	return "rpt_test", nil
}

func (f *fakeExec) Starts() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.starts
}

func (f *fakeExec) RecordMissed(_ context.Context, _ string, plannedAt time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.missed = append(f.missed, plannedAt)
	return nil
}

func (f *fakeExec) Missed() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.missed)
}

func TestManagerTriggerAndOverlapSkip(t *testing.T) {
	exec := &fakeExec{started: make(chan struct{}, 8), release: make(chan struct{})}
	events := make(chan Event, 64)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	m := New(exec, []model.Task{{ID: "t1", Name: "巡检", Interval: "20ms"}}, log, func(e Event) {
		select {
		case events <- e:
		default:
		}
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := m.Start(ctx); err != nil {
		t.Fatal(err)
	}

	select {
	case <-exec.started:
	case <-time.After(2 * time.Second):
		m.Stop()
		t.Fatal("task did not trigger")
	}

	overlap := false
	deadline := time.After(2 * time.Second)
	for !overlap {
		select {
		case e := <-events:
			if e.Kind == "overlap_skip" {
				overlap = true
			}
		case <-deadline:
			close(exec.release)
			m.Stop()
			t.Fatal("overlap_skip not observed")
		}
	}

	close(exec.release)
	m.Stop()
	if exec.Starts() < 1 {
		t.Fatal("executor never started")
	}
}

func TestManagerDisabledTaskNotStarted(t *testing.T) {
	disabled := false
	exec := &fakeExec{started: make(chan struct{}, 8), release: make(chan struct{})}
	m := New(exec, []model.Task{{ID: "t1", Interval: "10ms", Enabled: &disabled}}, nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case <-exec.started:
		m.Stop()
		t.Fatal("disabled task should not trigger")
	case <-time.After(100 * time.Millisecond):
	}
	m.Stop()
}
func TestManagerRecordsMissed(t *testing.T) {
	exec := &fakeExec{started: make(chan struct{}, 8), release: make(chan struct{})}
	var mu sync.Mutex
	nowVal := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	m := New(exec, []model.Task{{ID: "t1", Interval: "10ms"}}, nil, nil)
	m.SetNow(func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return nowVal
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case <-exec.started:
	case <-time.After(2 * time.Second):
		t.Fatal("task did not trigger")
	}

	// 时钟前跳 1 秒：下一轮触发时调度器应判定 missed 并落记录。
	mu.Lock()
	nowVal = nowVal.Add(time.Second)
	mu.Unlock()

	deadline := time.After(2 * time.Second)
	for exec.Missed() == 0 {
		select {
		case <-deadline:
			close(exec.release)
			m.Stop()
			t.Fatal("missed run not recorded")
		case <-time.After(5 * time.Millisecond):
		}
	}
	close(exec.release)
	m.Stop()
}

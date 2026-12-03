package notify

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"
)

type fakeChannel struct {
	mu        sync.Mutex
	calls     int
	failTimes int
	err       error
}

func (f *fakeChannel) Name() string { return "fake" }

func (f *fakeChannel) Send(context.Context, Notification) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.calls <= f.failTimes {
		return f.err
	}
	return nil
}

func (f *fakeChannel) Calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func TestDispatcherRetriesThenSucceeds(t *testing.T) {
	ch := &fakeChannel{failTimes: 2, err: errors.New("boom")}
	var mu sync.Mutex
	var resultErr error
	var resultID string
	done := make(chan struct{})
	d := NewDispatcher([]Channel{ch}, 8, 1, 3, []time.Duration{time.Millisecond},
		func(id string, err error) {
			mu.Lock()
			resultID, resultErr = id, err
			mu.Unlock()
			close(done)
		},
		slog.New(slog.NewTextHandler(io.Discard, nil)))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	d.Start(ctx)
	if !d.Enqueue(Notification{AlertID: "a1"}) {
		t.Fatal("enqueue failed")
	}

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("timeout waiting for result")
	}
	mu.Lock()
	defer mu.Unlock()
	if resultID != "a1" || resultErr != nil {
		t.Fatalf("result = %q,%v", resultID, resultErr)
	}
	if got := ch.Calls(); got != 3 {
		t.Fatalf("calls = %d, want 3", got)
	}
}

func TestDispatcherExhaustsRetries(t *testing.T) {
	ch := &fakeChannel{failTimes: 99, err: errors.New("always")}
	var mu sync.Mutex
	var resultErr error
	done := make(chan struct{})
	d := NewDispatcher([]Channel{ch}, 8, 1, 2, []time.Duration{time.Millisecond},
		func(_ string, err error) {
			mu.Lock()
			resultErr = err
			mu.Unlock()
			close(done)
		}, nil)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	d.Start(ctx)
	d.Enqueue(Notification{AlertID: "a2"})

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("timeout")
	}
	mu.Lock()
	defer mu.Unlock()
	if resultErr == nil {
		t.Fatal("expected final error")
	}
	if got := ch.Calls(); got != 3 {
		t.Fatalf("calls = %d, want 3 (1 + 2 retries)", got)
	}
}

func TestDispatcherNoChannel(t *testing.T) {
	d := NewDispatcher(nil, 1, 1, 0, nil, nil, nil)
	if d.Enqueue(Notification{AlertID: "x"}) {
		t.Fatal("enqueue should fail without channels")
	}
}

package notify

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// ResultFunc 回调投递结果（用于写 notify_error / last_notified_at）。
type ResultFunc func(alertID string, err error)

// Dispatcher 异步投递通知：有界队列 + 固定 worker + 指数退避重试。
type Dispatcher struct {
	channels []Channel
	queue    chan Notification
	workers  int
	retryMax int
	backoff  []time.Duration
	onResult ResultFunc
	log      *slog.Logger
	wg       sync.WaitGroup
}

// NewDispatcher 创建投递器。
func NewDispatcher(channels []Channel, queueSize, workers, retryMax int, backoff []time.Duration, onResult ResultFunc, log *slog.Logger) *Dispatcher {
	if queueSize <= 0 {
		queueSize = 256
	}
	if workers <= 0 {
		workers = 2
	}
	if len(backoff) == 0 {
		backoff = []time.Duration{time.Second, 2 * time.Second, 4 * time.Second}
	}
	d := &Dispatcher{
		channels: channels,
		queue:    make(chan Notification, queueSize),
		workers:  workers,
		retryMax: retryMax,
		backoff:  backoff,
		onResult: onResult,
		log:      log,
	}
	return d
}

// Start 启动 worker；ctx 取消即退出。
func (d *Dispatcher) Start(ctx context.Context) {
	for i := 0; i < d.workers; i++ {
		d.wg.Add(1)
		go d.worker(ctx)
	}
}

// Wait 等待 worker 退出（调用前先取消 Start 的 ctx）。
func (d *Dispatcher) Wait() { d.wg.Wait() }

// Enqueue 非阻塞入队；无渠道或队列满返回 false。
func (d *Dispatcher) Enqueue(n Notification) bool {
	if len(d.channels) == 0 {
		return false
	}
	select {
	case d.queue <- n:
		return true
	default:
		if d.log != nil {
			d.log.Warn("notify queue full", "alert_id", n.AlertID)
		}
		return false
	}
}

func (d *Dispatcher) worker(ctx context.Context) {
	defer d.wg.Done()
	for {
		select {
		case n := <-d.queue:
			d.deliver(ctx, n)
		case <-ctx.Done():
			return
		}
	}
}

func (d *Dispatcher) deliver(ctx context.Context, n Notification) {
	pending := d.channels
	var lastErr error
	for attempt := 0; attempt <= d.retryMax; attempt++ {
		if attempt > 0 {
			delay := d.backoff[min(attempt-1, len(d.backoff)-1)]
			select {
			case <-time.After(delay):
			case <-ctx.Done():
				return
			}
		}
		var failed []Channel
		for _, ch := range pending {
			if err := ch.Send(ctx, n); err != nil {
				lastErr = err
				failed = append(failed, ch)
				if d.log != nil {
					d.log.Warn("notify failed", "channel", ch.Name(), "alert_id", n.AlertID, "error", err)
				}
			}
		}
		if len(failed) == 0 {
			if d.onResult != nil {
				d.onResult(n.AlertID, nil)
			}
			return
		}
		pending = failed
	}
	if d.onResult != nil {
		d.onResult(n.AlertID, lastErr)
	}
}

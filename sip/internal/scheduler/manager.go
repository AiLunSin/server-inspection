package scheduler

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"sip/internal/model"
)

// Executor 是调度器依赖的执行入口（engine 实现）。
type Executor interface {
	Run(ctx context.Context, taskID string, trigger model.Trigger, plannedAt time.Time) (string, error)
	// RecordMissed 记录被跳过的计划触发点（落 missed 运行记录）。
	RecordMissed(ctx context.Context, taskID string, plannedAt time.Time) error
}

// Event 调度事件（触发、重叠跳过、错过、错误），供审计/日志使用。
type Event struct {
	TaskID string
	Kind   string
	At     time.Time
	Detail string
}

// EventFunc 接收调度事件。
type EventFunc func(Event)

// Manager 管理多任务独立调度。
type Manager struct {
	exec    Executor
	tasks   []model.Task
	log     *slog.Logger
	onEvent EventFunc
	now     func() time.Time

	mu     sync.Mutex
	locks  map[string]*sync.Mutex
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// New 创建调度器。
func New(exec Executor, tasks []model.Task, log *slog.Logger, onEvent EventFunc) *Manager {
	m := &Manager{exec: exec, tasks: tasks, log: log, onEvent: onEvent, now: time.Now, locks: map[string]*sync.Mutex{}}
	for _, t := range tasks {
		m.locks[t.ID] = &sync.Mutex{}
	}
	return m
}

// SetNow 注入时钟（测试用）。
func (m *Manager) SetNow(f func() time.Time) { m.now = f }

// Start 为每个启用任务启动独立调度协程。
func (m *Manager) Start(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	m.mu.Lock()
	m.cancel = cancel
	m.mu.Unlock()

	for _, t := range m.tasks {
		if !t.IsEnabled() {
			continue
		}
		sched, err := FromTask(t)
		if err != nil {
			cancel()
			return err
		}
		m.startTask(ctx, t, sched)
	}
	return nil
}

// Stop 停止全部调度并等待在途协程。
func (m *Manager) Stop() {
	m.mu.Lock()
	cancel := m.cancel
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	m.wg.Wait()
}

func (m *Manager) startTask(ctx context.Context, t model.Task, sched Schedule) {
	lock := m.locks[t.ID]
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		next := sched.Next(m.now())
		for {
			if ctx.Err() != nil {
				return
			}
			now := m.now()
			if !next.After(now) {
				var skipped []time.Time
				next, skipped = sched.CatchUpSeries(next, now)
				for _, planned := range skipped {
					if err := m.exec.RecordMissed(ctx, t.ID, planned); err != nil {
						m.emit(Event{TaskID: t.ID, Kind: "error", At: planned, Detail: "record missed: " + err.Error()})
					}
				}
				if len(skipped) > 0 {
					m.emit(Event{TaskID: t.ID, Kind: "missed", At: now, Detail: fmt.Sprintf("skipped=%d", len(skipped))})
				}
				continue
			}
			timer := time.NewTimer(next.Sub(now))
			select {
			case <-timer.C:
			case <-ctx.Done():
				timer.Stop()
				return
			}
			planned := next
			next = sched.Next(next)

			if !lock.TryLock() {
				m.emit(Event{TaskID: t.ID, Kind: "overlap_skip", At: planned, Detail: "上一轮尚未结束"})
				continue
			}
			go func(planned time.Time) {
				defer lock.Unlock()
				runID, err := m.exec.Run(ctx, t.ID, model.TriggerCron, planned)
				if err != nil {
					m.emit(Event{TaskID: t.ID, Kind: "error", At: planned, Detail: err.Error()})
					return
				}
				m.emit(Event{TaskID: t.ID, Kind: "trigger", At: planned, Detail: runID})
			}(planned)
		}
	}()
}

func (m *Manager) emit(e Event) {
	if e.At.IsZero() {
		e.At = m.now()
	}
	if m.log != nil {
		m.log.Info("scheduler event", "task", e.TaskID, "kind", e.Kind, "detail", e.Detail)
	}
	if m.onEvent != nil {
		m.onEvent(e)
	}
}

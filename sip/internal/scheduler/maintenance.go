package scheduler

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"sip/internal/store"
)

// Maintenance 负责小时 rollup 与过期数据清理。
type Maintenance struct {
	store      *store.Store
	log        *slog.Logger
	detailDays int
	rollupDays int
	now        func() time.Time

	lastRollup time.Time
	lastPurge  time.Time
	cancel     context.CancelFunc
	wg         sync.WaitGroup
}

// NewMaintenance 创建维护任务。
func NewMaintenance(st *store.Store, detailDays, rollupDays int, log *slog.Logger) *Maintenance {
	if detailDays <= 0 {
		detailDays = 30
	}
	if rollupDays <= 0 {
		rollupDays = 365
	}
	return &Maintenance{store: st, log: log, detailDays: detailDays, rollupDays: rollupDays, now: time.Now}
}

// SetNow 注入时钟（测试用）。
func (m *Maintenance) SetNow(f func() time.Time) { m.now = f }

// Start 每分钟检查一次；ctx 取消后退出。
func (m *Maintenance) Start(ctx context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	m.cancel = cancel
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		m.RunOnce(m.now())
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				m.RunOnce(m.now())
			case <-ctx.Done():
				return
			}
		}
	}()
}

// Stop 停止维护协程。
func (m *Maintenance) Stop() {
	if m.cancel != nil {
		m.cancel()
	}
	m.wg.Wait()
}

// RunOnce 执行一次 rollup 与清理，返回处理行数。
func (m *Maintenance) RunOnce(now time.Time) (rolled, purgedSamples, purgedRollups int64, err error) {
	previousHour := now.UTC().Truncate(time.Hour).Add(-time.Hour)
	if !previousHour.Equal(m.lastRollup) {
		rolled, err = m.store.RollupHour(context.Background(), previousHour)
		if err != nil {
			if m.log != nil {
				m.log.Error("rollup failed", "hour", previousHour, "error", err)
			}
			return
		}
		m.lastRollup = previousHour
	}

	day := now.UTC().Truncate(24 * time.Hour)
	if now.UTC().Hour() >= 3 && !day.Equal(m.lastPurge) {
		detailCutoff := now.UTC().AddDate(0, 0, -m.detailDays)
		rollupCutoff := now.UTC().AddDate(0, 0, -m.rollupDays)
		purgedSamples, err = m.store.PurgeSamplesBefore(context.Background(), detailCutoff)
		if err != nil {
			return
		}
		purgedRollups, err = m.store.PurgeRollupsBefore(context.Background(), rollupCutoff)
		if err != nil {
			return
		}
		m.lastPurge = day
		if m.log != nil {
			m.log.Info("retention purge", "samples", purgedSamples, "rollups", purgedRollups)
		}
	}
	return
}

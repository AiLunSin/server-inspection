package engine

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"sip/internal/alert"
	"sip/internal/analyze"
	"sip/internal/collector"
	"sip/internal/config"
	"sip/internal/logging"
	"sip/internal/model"
	"sip/internal/report"
	"sip/internal/store"
)

// Engine 负责一次巡检的编排：并发池 + 每主机超时 + 网络类重试 + 失败隔离。
type Engine struct {
	store     *store.Store
	loaded    *config.Loaded
	parsers   *analyze.Registry
	collector collector.Collector
	log       *slog.Logger
	alerts    *alert.Evaluator
}

// New 创建执行引擎。
func New(st *store.Store, loaded *config.Loaded, parsers *analyze.Registry, col collector.Collector, log *slog.Logger) *Engine {
	return &Engine{store: st, loaded: loaded, parsers: parsers, collector: col, log: log}
}

// SetAlertEvaluator 注入告警状态机（未注入则只出报告不出告警）。
func (e *Engine) SetAlertEvaluator(ev *alert.Evaluator) { e.alerts = ev }

type hostResult struct {
	hostID  string
	ok      bool
	health  model.Health
	hr      model.HostRun
	samples []model.Sample
}

// Run 执行一次巡检并返回 run ID。
func (e *Engine) Run(ctx context.Context, taskID string, trigger model.Trigger, plannedAt time.Time) (string, error) {
	task, ok := e.loaded.Index.TaskByID[taskID]
	if !ok {
		return "", fmt.Errorf("unknown task %q", taskID)
	}
	if plannedAt.IsZero() {
		plannedAt = time.Now()
	}
	hosts := e.loaded.TargetHosts(task)
	items := e.loaded.TaskItems(task)

	run := model.Run{
		ID:        model.NewRunID(),
		TaskID:    taskID,
		Trigger:   trigger,
		PlannedAt: plannedAt,
		StartedAt: time.Now(),
		Status:    model.RunRunning,
		Overall:   model.HealthUnknown,
		HostTotal: len(hosts),
	}
	if err := e.store.CreateRun(ctx, run); err != nil {
		return "", err
	}

	results := make(chan hostResult, len(hosts))
	sem := make(chan struct{}, e.concurrency())
	var wg sync.WaitGroup

	for _, h := range hosts {
		h := h
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				results <- hostResult{
					hostID: h.ID(),
					ok:     false,
					health: e.failedHealth(task),
					hr: model.HostRun{
						RunID:     run.ID,
						HostID:    h.ID(),
						Status:    "failed",
						Health:    e.failedHealth(task),
						ErrorCode: model.CodeTimeout,
						ErrorMsg:  "run canceled before scheduling",
					},
				}
				return
			}
			results <- e.runHostSafe(ctx, run.ID, task, h, items)
		}()
	}
	wg.Wait()
	close(results)

	okCount, failCount := 0, 0
	overall := model.HealthHealthy
	samplesByHost := map[string][]model.Sample{}
	for r := range results {
		if r.ok {
			okCount++
			overall = model.MaxHealth(overall, r.health)
			samplesByHost[r.hostID] = r.samples
			continue
		}
		failCount++
		overall = model.MaxHealth(overall, r.health)
	}

	if len(hosts) > 0 && failCount == len(hosts) {
		overall = model.HealthCritical
	}
	if err := e.store.MarkRunFinished(ctx, run.ID, overall, okCount, failCount, time.Now()); err != nil {
		return run.ID, err
	}
	if e.alerts != nil {
		if n, err := e.alerts.Evaluate(ctx, task, run.ID, samplesByHost); err != nil {
			e.log.Error("alert evaluation failed", "run_id", run.ID, "error", err)
		} else if n > 0 {
			e.log.Info("alerts emitted", "run_id", run.ID, "count", n)
		}
	}
	e.log.Info("run finished", "run_id", run.ID, "task", taskID, "overall", overall, "ok", okCount, "fail", failCount)
	return run.ID, nil
}

func (e *Engine) runHostSafe(ctx context.Context, runID string, task model.Task, h model.Host, items []model.ItemKey) (res hostResult) {
	defer func() {
		if r := recover(); r != nil {
			e.log.Error("host collection panicked", "host", h.ID(), "panic", fmt.Sprint(r))
			hr := model.HostRun{
				RunID: runID, HostID: h.ID(), Status: "failed", Health: e.failedHealth(task),
				ErrorCode: model.CodeInternal, ErrorMsg: fmt.Sprintf("panic: %v", r),
			}
			_ = e.store.UpsertHostRun(ctx, hr)
			res = hostResult{hostID: h.ID(), ok: false, health: e.failedHealth(task), hr: hr}
		}
	}()
	return e.runHost(ctx, runID, task, h, items)
}

func (e *Engine) runHost(ctx context.Context, runID string, task model.Task, h model.Host, items []model.ItemKey) hostResult {
	start := time.Now()
	hr := model.HostRun{RunID: runID, HostID: h.ID(), Status: "ok"}

	fail := func(code, msg string) hostResult {
		hr.Status = "failed"
		hr.Health = e.failedHealth(task)
		hr.ErrorCode = code
		hr.ErrorMsg = logging.RedactString(msg)
		hr.DurationMS = time.Since(start).Milliseconds()
		_ = e.store.UpsertHostRun(ctx, hr)
		e.log.Warn("collect failed", "run_id", runID, "host", h.ID(), "code", code)
		return hostResult{hostID: h.ID(), ok: false, health: e.failedHealth(task), hr: hr}
	}

	hctx, cancel := context.WithTimeout(ctx, e.budget())
	defer cancel()

	res, err := e.collectWithRetry(hctx, h, items)
	if err != nil {
		code := ""
		var ce *model.CollectError
		if errors.As(err, &ce) {
			code = ce.Code
		}
		return fail(code, err.Error())
	}

	parser, ok := e.parsers.Get(h.OSFamily)
	if !ok {
		return fail(model.CodeOSUnsupported, "no parser for "+string(h.OSFamily))
	}
	samples := parser.Parse(analyze.Parsed{
		Sections:    res.Sections,
		Want:        items,
		CollectedAt: time.Now(),
		Disks:       h.Disks,
		Gap:         e.loaded.Config.Collect.CPUSampleGap.D(),
	})
	for i := range samples {
		samples[i].HostID = h.ID()
		attachThresholdSnapshot(task, &samples[i])
	}
	if err := e.store.BatchInsertSamples(ctx, runID, h.ID(), samples); err != nil {
		return fail(model.CodeStoreWrite, err.Error())
	}

	health := report.GradeSamples(task, samples)
	hr.Health = health
	hr.DurationMS = time.Since(start).Milliseconds()
	_ = e.store.UpsertHostRun(ctx, hr)
	return hostResult{hostID: h.ID(), ok: true, health: health, hr: hr, samples: samples}
}

// collectWithRetry 仅对网络类错误重试，认证/权限类不重试（避免锁账号）。
func (e *Engine) collectWithRetry(ctx context.Context, h model.Host, items []model.ItemKey) (collector.CollectResult, error) {
	max := e.loaded.Config.Collect.Retry.Max
	if max < 0 {
		max = 0
	}
	backoff := e.loaded.Config.Collect.Retry.Backoff

	for attempt := 0; ; attempt++ {
		res, err := e.collector.Collect(ctx, h, items)
		if err == nil {
			return res, nil
		}
		var ce *model.CollectError
		if !errors.As(err, &ce) || !ce.Retryable() || attempt >= max {
			return res, err
		}
		delay := time.Second
		if attempt < len(backoff) && backoff[attempt].D() > 0 {
			delay = backoff[attempt].D()
		}
		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return res, model.ErrorForKind(model.KindTimeout, ctx.Err().Error())
		}
	}
}

func (e *Engine) concurrency() int {
	n := e.loaded.Config.Collect.Concurrency
	if n <= 0 {
		n = 10
	}
	return n
}

func (e *Engine) budget() time.Duration {
	d := e.loaded.Config.Collect.HostBudget.D()
	if d <= 0 {
		d = 5 * time.Second
	}
	return d
}

// RecordMissed 为被调度器跳过的计划触发点落一条 missed 运行记录（T23）。
func (e *Engine) RecordMissed(ctx context.Context, taskID string, plannedAt time.Time) error {
	if plannedAt.IsZero() {
		plannedAt = time.Now()
	}
	run := model.Run{
		ID:        model.NewRunID(),
		TaskID:    taskID,
		Trigger:   model.TriggerCron,
		PlannedAt: plannedAt,
		StartedAt: plannedAt,
		Status:    model.RunMissed,
		Overall:   model.HealthUnknown,
	}
	if err := e.store.CreateRun(ctx, run); err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return nil
		}
		return err
	}
	return e.store.MarkRunStatus(ctx, run.ID, model.RunMissed, plannedAt)
}

func (e *Engine) failedHealth(task model.Task) model.Health {
	if task.FailedSeverity() == model.SeverityWarning {
		return model.HealthWarning
	}
	return model.HealthCritical
}

// attachThresholdSnapshot 把当时的阈值写入 detail_json，保证改规则不改写历史报告（T22）。
func attachThresholdSnapshot(task model.Task, smp *model.Sample) {
	th, ok := task.Thresholds[smp.Key]
	if !ok {
		return
	}
	if smp.Detail == nil {
		smp.Detail = map[string]any{}
	}
	smp.Detail["threshold"] = map[string]any{
		"warning":    th.Warning,
		"critical":   th.Critical,
		"for":        th.For,
		"warning_on": th.WarningOn,
	}
}

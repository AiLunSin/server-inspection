package engine

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"sip/internal/analyze"
	"sip/internal/collector"
	"sip/internal/config"
	"sip/internal/logging"
	"sip/internal/model"
	"sip/internal/report"
	"sip/internal/store"
)

// Engine 负责一次巡检的编排（M0：单主机串行；M1 升级并发池）。
type Engine struct {
	store     *store.Store
	loaded    *config.Loaded
	parsers   *analyze.Registry
	collector collector.Collector
	log       *slog.Logger
}

// New 创建执行引擎。
func New(st *store.Store, loaded *config.Loaded, parsers *analyze.Registry, col collector.Collector, log *slog.Logger) *Engine {
	return &Engine{store: st, loaded: loaded, parsers: parsers, collector: col, log: log}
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

	okCount, failCount := 0, 0
	overall := model.HealthHealthy

	for _, h := range hosts {
		start := time.Now()
		hr := model.HostRun{RunID: run.ID, HostID: h.ID(), Status: "ok"}
		res, err := e.collector.Collect(ctx, h, items)
		if err != nil {
			ce, _ := model.IsCollectError(err)
			code := ""
			if ce != nil {
				code = ce.Code
			}
			hr.Status = "failed"
			hr.ErrorCode = code
			hr.ErrorMsg = logging.RedactString(err.Error())
			hr.DurationMS = time.Since(start).Milliseconds()
			_ = e.store.UpsertHostRun(ctx, hr)
			failCount++
			overall = model.MaxHealth(overall, e.failedHealth(task))
			e.log.Warn("collect failed", "run_id", run.ID, "host", h.ID(), "code", code)
			continue
		}
		parser, ok := e.parsers.Get(h.OSFamily)
		if !ok {
			hr.Status = "failed"
			hr.ErrorCode = model.CodeOSUnsupported
			hr.ErrorMsg = "no parser for " + string(h.OSFamily)
			hr.DurationMS = time.Since(start).Milliseconds()
			_ = e.store.UpsertHostRun(ctx, hr)
			failCount++
			overall = model.MaxHealth(overall, e.failedHealth(task))
			continue
		}
		samples := parser.Parse(analyze.Parsed{
			Sections:    res.Sections,
			Want:        items,
			CollectedAt: time.Now(),
		})
		for i := range samples {
			samples[i].HostID = h.ID()
		}
		if err := e.store.BatchInsertSamples(ctx, run.ID, h.ID(), samples); err != nil {
			hr.Status = "failed"
			hr.ErrorCode = model.CodeStoreWrite
			hr.ErrorMsg = err.Error()
			hr.DurationMS = time.Since(start).Milliseconds()
			_ = e.store.UpsertHostRun(ctx, hr)
			failCount++
			overall = model.MaxHealth(overall, e.failedHealth(task))
			continue
		}
		hr.DurationMS = time.Since(start).Milliseconds()
		_ = e.store.UpsertHostRun(ctx, hr)
		okCount++
		overall = model.MaxHealth(overall, report.GradeSamples(task, samples))
	}

	if len(hosts) > 0 && failCount == len(hosts) {
		overall = model.HealthCritical
	}
	if err := e.store.MarkRunFinished(ctx, run.ID, overall, okCount, failCount, time.Now()); err != nil {
		return run.ID, err
	}
	e.log.Info("run finished", "run_id", run.ID, "task", taskID, "overall", overall, "ok", okCount, "fail", failCount)
	return run.ID, nil
}

func (e *Engine) failedHealth(task model.Task) model.Health {
	if task.FailedSeverity() == model.SeverityWarning {
		return model.HealthWarning
	}
	return model.HealthCritical
}

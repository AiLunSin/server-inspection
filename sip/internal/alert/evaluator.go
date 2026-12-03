package alert

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"sip/internal/model"
	"sip/internal/notify"
	"sip/internal/report"
	"sip/internal/store"
)

// Sink 是通知入口（dispatcher 实现）。
type Sink interface {
	Enqueue(n notify.Notification) bool
}

// Evaluator 把一次巡检样本推进告警状态机（pending → firing → acked → resolved）。
type Evaluator struct {
	store    *store.Store
	sink     Sink
	suppress time.Duration
	repeat   time.Duration
	log      *slog.Logger
	now      func() time.Time
}

// New 创建告警评估器。
func New(st *store.Store, sink Sink, suppress, repeat time.Duration, log *slog.Logger) *Evaluator {
	if suppress <= 0 {
		suppress = 10 * time.Minute
	}
	if repeat <= 0 {
		repeat = time.Hour
	}
	return &Evaluator{store: st, sink: sink, suppress: suppress, repeat: repeat, log: log, now: time.Now}
}

// SetNow 注入时钟（测试用）。
func (e *Evaluator) SetNow(f func() time.Time) { e.now = f }

// Evaluate 处理一次 run 的全部主机样本，返回发出的通知数。
func (e *Evaluator) Evaluate(ctx context.Context, task model.Task, runID string, samplesByHost map[string][]model.Sample) (int, error) {
	at := e.now()
	seen := map[string]bool{}
	events := 0

	for hostID, samples := range samplesByHost {
		for _, smp := range samples {
			sev, hit := report.SeverityOf(task, smp)
			if !hit {
				continue
			}
			ruleID := string(smp.Key)
			fp := Fingerprint(hostID, smp.Key, smp.Instance, ruleID)
			seen[fp] = true

			existing, err := e.store.FindAlertByFingerprint(ctx, fp)
			if err != nil {
				return events, err
			}
			a, event := e.decide(existing, task, runID, hostID, smp, sev, ruleID, at)
			if err := e.store.UpsertAlert(ctx, a); err != nil {
				return events, err
			}
			if event != "" && e.emit(ctx, a, event, at) {
				events++
			}
		}
	}

	active, err := e.store.ListAlertsByTask(ctx, task.ID)
	if err != nil {
		return events, err
	}
	for _, a := range active {
		if a.Status == model.AlertResolved || seen[a.Fingerprint] {
			continue
		}
		// 采集失败 ≠ 已恢复：该主机本轮没有样本时保持告警原状态。
		if _, evaluated := samplesByHost[a.HostID]; !evaluated {
			continue
		}
		prior := a.Status
		a.Status = model.AlertResolved
		a.ResolvedAt = &at
		a.LastAt = at
		a.Streak = 0
		if err := e.store.UpsertAlert(ctx, a); err != nil {
			return events, err
		}
		if prior == model.AlertFiring || prior == model.AlertAcked {
			if e.emit(ctx, a, "resolved", at) {
				events++
			}
		}
	}
	return events, nil
}

func (e *Evaluator) decide(existing *model.Alert, task model.Task, runID, hostID string, smp model.Sample, sev model.Severity, ruleID string, at time.Time) (model.Alert, string) {
	th := task.Thresholds[smp.Key]
	forN := th.For

	var a model.Alert
	event := ""
	if existing == nil {
		a = model.Alert{
			ID:          model.NewULID(),
			Fingerprint: Fingerprint(hostID, smp.Key, smp.Instance, ruleID),
			FirstAt:     at,
			Level:       sev,
			Streak:      1,
		}
		a.Status = model.AlertPending
		if forN <= 1 {
			a.Status = model.AlertFiring
			event = "firing"
		}
	} else {
		a = *existing
		if a.Status == model.AlertResolved {
			a.FirstAt = at
			a.Streak = 1
			a.AckedAt = nil
			a.ResolvedAt = nil
			a.LastNotifiedAt = nil
			a.NotifyError = ""
			a.Status = model.AlertPending
			if forN <= 1 {
				a.Status = model.AlertFiring
				event = "firing"
			}
		} else {
			a.Streak++
			prior := a.Status
			if forN <= 1 || a.Streak >= forN {
				if prior != model.AlertAcked {
					a.Status = model.AlertFiring
				}
				if prior == model.AlertPending {
					event = "firing"
				}
			} else {
				a.Status = model.AlertPending
			}
			if prior == model.AlertFiring && e.canRepeat(a, at) {
				event = "repeat"
			}
			if prior == model.AlertAcked && a.Status == model.AlertFiring && e.canRepeat(a, at) {
				event = "repeat"
			}
		}
	}

	a.TaskID = task.ID
	a.RunID = runID
	a.HostID = hostID
	a.ItemKey = smp.Key
	a.Instance = smp.Instance
	a.RuleID = ruleID
	a.Value = smp.Value
	a.SampleStatus = string(smp.Status)
	a.Threshold = describeThreshold(th)
	a.LastAt = at
	a.Level = maxSeverity(a.Level, sev)
	if a.FirstAt.IsZero() {
		a.FirstAt = at
	}
	// 级别升级时立即再通知一次（不受 repeat 间隔限制，但仍受 suppress 窗口保护）。
	if event == "" && existing != nil && existing.Status == model.AlertFiring && a.Level != existing.Level && e.canRepeat(a, at) {
		event = "firing"
	}
	return a, event
}

func (e *Evaluator) emit(ctx context.Context, a model.Alert, event string, at time.Time) bool {
	if e.sink == nil {
		a.NotifyError = model.CodeNotifyNoChannel
		_ = e.store.UpsertAlert(ctx, a)
		return false
	}
	var value *float64
	if a.SampleStatus == "" || a.SampleStatus == string(model.SampleOK) {
		v := a.Value
		value = &v
	}
	threshold := a.Threshold
	if a.SampleStatus != "" && a.SampleStatus != string(model.SampleOK) {
		threshold = ""
	}
	n := notify.NewMessage(event, a.ID, a.TaskID, a.HostID, string(a.ItemKey), a.Instance,
		a.RuleID, string(a.Level), string(a.Status), value, threshold, at)
	n.SampleStatus = a.SampleStatus
	if !e.sink.Enqueue(n) {
		return false
	}
	if err := e.store.MarkAlertNotified(ctx, a.ID, at); err != nil && e.log != nil {
		e.log.Warn("mark notified failed", "alert_id", a.ID, "error", err)
	}
	return true
}

func (e *Evaluator) canRepeat(a model.Alert, at time.Time) bool {
	if a.LastNotifiedAt == nil {
		return true
	}
	interval := e.repeat
	if e.suppress > interval {
		interval = e.suppress
	}
	return at.Sub(*a.LastNotifiedAt) >= interval
}

func maxSeverity(a, b model.Severity) model.Severity {
	if a == model.SeverityCritical || b == model.SeverityCritical {
		return model.SeverityCritical
	}
	if a == model.SeverityWarning || b == model.SeverityWarning {
		return model.SeverityWarning
	}
	return b
}

func describeThreshold(th model.Threshold) string {
	if len(th.WarningOn) > 0 {
		return "state in [" + strings.Join(th.WarningOn, ",") + "]"
	}
	if th.Critical > 0 {
		return fmt.Sprintf("critical>=%g", th.Critical)
	}
	if th.Warning > 0 {
		return fmt.Sprintf("warning>=%g", th.Warning)
	}
	return ""
}

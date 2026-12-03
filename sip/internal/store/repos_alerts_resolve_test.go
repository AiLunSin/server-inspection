package store

import (
	"context"
	"testing"
	"time"

	"sip/internal/model"
)

func TestResolveAlertsForTaskExceptHosts(t *testing.T) {
	st, err := Open(t.TempDir() + "/sip.db")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	mk := func(id, fp, task, host string) model.Alert {
		return model.Alert{
			ID: id, Fingerprint: fp, TaskID: task, HostID: host,
			ItemKey: model.ItemCPUUsage, RuleID: "cpu.usage",
			Level: model.SeverityWarning, Status: model.AlertFiring,
			FirstAt: now, LastAt: now,
		}
	}
	for _, a := range []model.Alert{
		mk("a1", "f1", "t1", "h1"),
		mk("a2", "f2", "t1", "h2"),
		mk("a3", "f3", "t2", "h1"),
	} {
		if err := st.UpsertAlert(ctx, a); err != nil {
			t.Fatal(err)
		}
	}

	n, err := st.ResolveAlertsForTaskExceptHosts(ctx, "t1", []string{"h2"}, now)
	if err != nil || n != 1 {
		t.Fatalf("resolve n=%d err=%v", n, err)
	}
	a1, _ := st.FindAlertByFingerprint(ctx, "f1")
	a2, _ := st.FindAlertByFingerprint(ctx, "f2")
	a3, _ := st.FindAlertByFingerprint(ctx, "f3")
	if a1.Status != model.AlertResolved || a1.ResolvedAt == nil {
		t.Fatalf("a1 = %#v", a1)
	}
	if a2.Status != model.AlertFiring || a3.Status != model.AlertFiring {
		t.Fatalf("a2=%s a3=%s", a2.Status, a3.Status)
	}

	// 目标任务没有主机时，全部活跃告警应被解决。
	n, err = st.ResolveAlertsForTaskExceptHosts(ctx, "t1", nil, now)
	if err != nil || n != 1 {
		t.Fatalf("resolve all n=%d err=%v", n, err)
	}
	a2, _ = st.FindAlertByFingerprint(ctx, "f2")
	if a2.Status != model.AlertResolved {
		t.Fatalf("a2 = %s", a2.Status)
	}
}

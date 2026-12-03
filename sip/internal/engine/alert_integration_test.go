package engine

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"sip/internal/alert"
	"sip/internal/analyze"
	"sip/internal/analyze/linux"
	sshcollector "sip/internal/collector/ssh"
	"sip/internal/config"
	"sip/internal/model"
	"sip/internal/notify"
	notifywebhook "sip/internal/notify/webhook"
	"sip/internal/store"
	"sip/internal/testutil"
)

// TestAlertFiringReachesWebhook 验证「采集 → 规则 → 告警 → Webhook」全链路（T26/T40 近似）。
func TestAlertFiringReachesWebhook(t *testing.T) {
	received := make(chan notify.Notification, 4)
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var n notify.Notification
		_ = json.NewDecoder(r.Body).Decode(&n)
		received <- n
		w.WriteHeader(http.StatusOK)
	}))
	defer hook.Close()

	highCPU := "@@sip:begin\n" +
		"@@sip:section proc.stat.1\ncpu  1000 0 0 9000 0 0 0 0 0 0\n" +
		"@@sip:section clock\n100\n" +
		"@@sip:section proc.stat.2\ncpu  2000 0 0 9000 0 0 0 0 0 0\n" +
		"@@sip:end\n"

	pseudo, err := testutil.NewPseudoSSH(testutil.Options{
		Password: "pw",
		Exec: func(cmd string, _ []byte) (string, int) {
			if strings.Contains(cmd, "sh -s") {
				return highCPU, 0
			}
			return "", 0
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer pseudo.Close()

	hostAddr, portStr, err := net.SplitHostPort(pseudo.Addr)
	if err != nil {
		t.Fatal(err)
	}
	port, _ := strconv.Atoi(portStr)
	host := model.Host{
		Name: "h1", Address: hostAddr, Port: port, OSFamily: model.OSLinux,
		Auth: model.HostAuth{Type: "password", User: "tester", Password: "pw"},
	}
	task := model.Task{
		ID: "t1", Name: "巡检", Interval: "5m",
		Items:      []model.ItemKey{model.ItemCPUUsage},
		Thresholds: map[model.ItemKey]model.Threshold{model.ItemCPUUsage: {Warning: 70, Critical: 90}},
	}
	cfg := model.Config{Hosts: []model.Host{host}, Tasks: []model.Task{task}}
	cfg.Collect.Concurrency = 1
	cfg.Collect.HostBudget = model.Duration(3 * time.Second)
	cfg.Collect.ConnectTimeout = model.Duration(2 * time.Second)
	cfg.Collect.Retry.Max = 0
	loaded := &config.Loaded{
		Config: cfg,
		Index:  config.Index{HostByName: map[string]model.Host{"h1": host}, TaskByID: map[string]model.Task{"t1": task}},
	}

	st, err := store.Open(filepath.Join(t.TempDir(), "sip.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	disp := notify.NewDispatcher([]notify.Channel{
		notifywebhook.New(hook.URL, "secret", nil),
	}, 8, 1, 2, []time.Duration{time.Millisecond}, nil, log)
	disp.Start(ctx)
	defer func() {
		cancel()
		disp.Wait()
	}()

	reg := analyze.NewRegistry()
	reg.Register(linux.NewParser())
	col := sshcollector.New(cfg.Collect, sshcollector.HostKeyPolicy{Insecure: true})
	eng := New(st, loaded, reg, col, log)
	eng.SetAlertEvaluator(alert.New(st, disp, time.Minute, time.Hour, log))

	runID, err := eng.Run(ctx, "t1", model.TriggerManual, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	view, _ := st.RunView(context.Background(), runID)
	if view.Run.Overall != model.HealthCritical {
		t.Fatalf("overall = %s", view.Run.Overall)
	}

	select {
	case n := <-received:
		if n.Event != "firing" || n.HostID != "h1" || n.ItemKey != string(model.ItemCPUUsage) {
			t.Fatalf("notification = %#v", n)
		}
		if n.Value == nil || *n.Value < 99 {
			t.Fatalf("value = %v", n.Value)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("webhook notification not received")
	}
}

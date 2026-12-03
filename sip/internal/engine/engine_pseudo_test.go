package engine

import (
	"context"
	"io"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"sip/internal/analyze"
	"sip/internal/analyze/linux"
	sshcollector "sip/internal/collector/ssh"
	"sip/internal/config"
	"sip/internal/model"
	"sip/internal/store"
	"sip/internal/testutil"
)

// TestRun30HostsOverPseudoSSH 验证 M1 DoD：30 台混合主机在一个周期内通过真实 SSH 链路完成采集。
func TestRun30HostsOverPseudoSSH(t *testing.T) {
	const password = "pw"
	srv, err := testutil.NewPseudoSSH(testutil.Options{
		Password: password,
		Exec: func(cmd string, _ []byte) (string, int) {
			if strings.Contains(cmd, "sh -s") {
				return "" +
					"@@sip:begin\n" +
					"@@sip:section proc.stat.1\ncpu  1000 0 500 8500 0 0 0 0 0 0\n" +
					"@@sip:section clock\n100\n" +
					"@@sip:section proc.meminfo\nMemTotal: 8000000 kB\nMemAvailable: 2000000 kB\n" +
					"@@sip:end\n", 0
			}
			return "", 0
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	hostAddr, portStr, err := net.SplitHostPort(srv.Addr)
	if err != nil {
		t.Fatal(err)
	}
	port, _ := strconv.Atoi(portStr)

	hosts := make([]model.Host, 0, 30)
	idx := map[string]model.Host{}
	for i := 0; i < 30; i++ {
		name := "h" + strconv.Itoa(i)
		h := model.Host{
			Name: name, Address: hostAddr, Port: port, OSFamily: model.OSLinux,
			Auth: model.HostAuth{Type: "password", User: "tester", Password: password},
		}
		hosts = append(hosts, h)
		idx[name] = h
	}
	task := model.Task{
		ID: "t1", Name: "巡检", Interval: "5m",
		Items: []model.ItemKey{model.ItemCPUUsage, model.ItemMemUsage},
	}
	cfg := model.Config{Hosts: hosts, Tasks: []model.Task{task}}
	cfg.Collect.Concurrency = 6
	cfg.Collect.HostBudget = model.Duration(3 * time.Second)
	cfg.Collect.ConnectTimeout = model.Duration(2 * time.Second)
	cfg.Collect.Retry.Max = 0
	loaded := &config.Loaded{
		Config: cfg,
		Index:  config.Index{HostByName: idx, TaskByID: map[string]model.Task{"t1": task}},
	}

	st, err := store.Open(t.TempDir() + "/sip.db")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	reg := analyze.NewRegistry()
	reg.Register(linux.NewParser())

	col := sshcollector.New(cfg.Collect, sshcollector.HostKeyPolicy{Insecure: true})
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	eng := New(st, loaded, reg, col, log)

	start := time.Now()
	runID, err := eng.Run(context.Background(), "t1", model.TriggerManual, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	view, err := st.RunView(context.Background(), runID)
	if err != nil {
		t.Fatal(err)
	}
	if view.Run.HostOK != 30 || view.Run.HostFail != 0 {
		t.Fatalf("ok/fail = %d/%d, want 30/0", view.Run.HostOK, view.Run.HostFail)
	}
	if elapsed := time.Since(start); elapsed > 10*time.Second {
		t.Fatalf("30 台耗时 %v，超出单周期预期", elapsed)
	}

}

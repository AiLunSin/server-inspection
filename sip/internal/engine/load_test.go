package engine

import (
	"context"
	"io"
	"log/slog"
	"net"
	"path/filepath"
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

const loadSections = "@@sip:begin\n" +
	"@@sip:section proc.stat.1\ncpu  1000 0 500 8500 0 0 0 0 0 0\n" +
	"@@sip:section clock\n100\n" +
	"@@sip:section proc.stat.2\ncpu  1100 0 600 8800 0 0 0 0 0 0\n" +
	"@@sip:section proc.meminfo\nMemTotal: 8000000 kB\nMemAvailable: 2000000 kB\n" +
	"@@sip:end\n"

// TestLoad100HostsPseudoSSH 是 T38 压测：100 台主机通过真实 SSH 链路在 1 分钟内完成。
func TestLoad100HostsPseudoSSH(t *testing.T) {
	const (
		password = "pw"
		n        = 100
	)
	srv, err := testutil.NewPseudoSSH(testutil.Options{
		Password: password,
		Exec: func(cmd string, _ []byte) (string, int) {
			if strings.Contains(cmd, "sh -s") {
				return loadSections, 0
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

	hosts := make([]model.Host, 0, n)
	idx := map[string]model.Host{}
	for i := 0; i < n; i++ {
		name := "h" + strconv.Itoa(i)
		h := model.Host{
			Name: name, Address: hostAddr, Port: port, OSFamily: model.OSLinux,
			Auth: model.HostAuth{Type: "password", User: "tester", Password: password},
		}
		hosts = append(hosts, h)
		idx[name] = h
	}
	task := model.Task{
		ID: "t1", Name: "压测", Interval: "5m",
		Items: []model.ItemKey{model.ItemCPUUsage, model.ItemMemUsage},
	}
	cfg := model.Config{Hosts: hosts, Tasks: []model.Task{task}}
	cfg.Collect.Concurrency = 10
	cfg.Collect.HostBudget = model.Duration(5 * time.Second)
	cfg.Collect.ConnectTimeout = model.Duration(2 * time.Second)
	cfg.Collect.Retry.Max = 0
	loaded := &config.Loaded{
		Config: cfg,
		Index:  config.Index{HostByName: idx, TaskByID: map[string]model.Task{"t1": task}},
	}

	st, err := store.Open(filepath.Join(t.TempDir(), "sip.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	reg := analyze.NewRegistry()
	reg.Register(linux.NewParser())
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	col := sshcollector.New(cfg.Collect, sshcollector.HostKeyPolicy{Insecure: true})
	eng := New(st, loaded, reg, col, log)

	start := time.Now()
	runID, err := eng.Run(context.Background(), "t1", model.TriggerManual, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	elapsed := time.Since(start)
	view, err := st.RunView(context.Background(), runID)
	if err != nil {
		t.Fatal(err)
	}
	if view.Run.HostOK != n || view.Run.HostFail != 0 {
		t.Fatalf("ok/fail = %d/%d, want %d/0", view.Run.HostOK, view.Run.HostFail, n)
	}
	if elapsed > time.Minute {
		t.Fatalf("100 台耗时 %v，超过 1 分钟门禁", elapsed)
	}
	t.Logf("100 hosts in %v", elapsed)
}

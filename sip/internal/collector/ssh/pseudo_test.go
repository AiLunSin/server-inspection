package ssh

import (
	"context"
	"errors"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"sip/internal/model"
	"sip/internal/testutil"
)

func hostFor(t *testing.T, addr string, family model.OSFamily, password string) model.Host {
	t.Helper()
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatal(err)
	}
	port, _ := strconv.Atoi(portStr)
	return model.Host{
		Name: "pseudo", Address: host, Port: port, OSFamily: family,
		Auth: model.HostAuth{Type: "password", User: "tester", Password: password},
	}
}

func collectorFor(addr string) *Collector {
	cfg := model.CollectConfig{
		ConnectTimeout: model.Duration(2 * time.Second),
		CommandTimeout: model.Duration(2 * time.Second),
		HostBudget:     model.Duration(2 * time.Second),
		CPUSampleGap:   model.Duration(0),
	}
	return New(cfg, HostKeyPolicy{Insecure: true})
}

func codeOf(err error) string {
	var ce *model.CollectError
	if errors.As(err, &ce) {
		return ce.Code
	}
	if err == nil {
		return ""
	}
	return "non-collector: " + err.Error()
}

const linuxSections = "@@sip:begin\n" +
	"@@sip:section proc.stat.1\ncpu  100 0 100 800 0 0 0 0 0 0\n" +
	"@@sip:section clock\n100\n" +
	"@@sip:section proc.meminfo\nMemTotal: 1000 kB\nMemAvailable: 400 kB\n" +
	"@@sip:end\n"

func TestPseudoSSHCollectAndProbe(t *testing.T) {
	var mu sync.Mutex
	var script string
	srv, err := testutil.NewPseudoSSH(testutil.Options{
		Exec: func(cmd string, stdin []byte) (string, int) {
			switch {
			case strings.Contains(cmd, "uname -s; uname -r"):
				return "Linux\n5.15.0-test\n", 0
			case strings.Contains(cmd, "sh -s"):
				mu.Lock()
				script = string(stdin)
				mu.Unlock()
				return linuxSections, 0
			}
			return "", 0
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	c := collectorFor(srv.Addr)
	host := hostFor(t, srv.Addr, model.OSLinux, "x")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	info, err := c.Probe(ctx, host)
	if err != nil {
		t.Fatalf("probe: %v", err)
	}
	if info.Family != model.OSLinux || info.Kernel != "5.15.0-test" {
		t.Fatalf("info = %#v", info)
	}

	res, err := c.Collect(ctx, host, []model.ItemKey{model.ItemCPUUsage, model.ItemMemUsage})
	if err != nil {
		t.Fatalf("collect: %v", err)
	}
	if !strings.Contains(res.Sections["proc.meminfo"], "MemAvailable") {
		t.Fatalf("sections = %#v", res.Sections)
	}
	mu.Lock()
	defer mu.Unlock()
	if !strings.Contains(script, "proc.stat.1") {
		t.Fatalf("stdin script = %q", script)
	}
	if strings.ContainsRune(script, '\r') {
		t.Fatal("送入远端的脚本含 CR")
	}
}

func TestPseudoSSHTruncatedIsBadData(t *testing.T) {
	srv, err := testutil.NewPseudoSSH(testutil.Options{
		Exec: func(cmd string, _ []byte) (string, int) {
			if strings.Contains(cmd, "sh -s") {
				return "@@sip:begin\n@@sip:section proc.stat.1\ncpu 1 2 3\n", 0
			}
			return "", 0
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err = collectorFor(srv.Addr).Collect(ctx, hostFor(t, srv.Addr, model.OSLinux, "x"), []model.ItemKey{model.ItemCPUUsage})
	if got := codeOf(err); got != model.CodeBadData {
		t.Fatalf("code = %q, want %s", got, model.CodeBadData)
	}
}

func TestPseudoSSHExitErrorIsolated(t *testing.T) {
	srv, err := testutil.NewPseudoSSH(testutil.Options{
		Exec: func(cmd string, _ []byte) (string, int) {
			if strings.Contains(cmd, "sh -s") {
				return "", 1
			}
			return "", 0
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err = collectorFor(srv.Addr).Collect(ctx, hostFor(t, srv.Addr, model.OSLinux, "x"), []model.ItemKey{model.ItemCPUUsage})
	if codeOf(err) == "" {
		t.Fatalf("expected error, got %v", err)
	}
}

func TestPseudoSSHAuthFailure(t *testing.T) {
	srv, err := testutil.NewPseudoSSH(testutil.Options{Password: "right"})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err = collectorFor(srv.Addr).Collect(ctx, hostFor(t, srv.Addr, model.OSLinux, "wrong"), []model.ItemKey{model.ItemCPUUsage})
	if got := codeOf(err); got != model.CodeAuth {
		t.Fatalf("code = %q, want %s", got, model.CodeAuth)
	}
}

func TestPseudoSSHTimeout(t *testing.T) {
	srv, err := testutil.NewPseudoSSH(testutil.Options{
		Exec: func(string, []byte) (string, int) {
			time.Sleep(300 * time.Millisecond)
			return "", 0
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err = collectorFor(srv.Addr).Collect(ctx, hostFor(t, srv.Addr, model.OSLinux, "x"), []model.ItemKey{model.ItemCPUUsage})
	if got := codeOf(err); got != model.CodeTimeout {
		t.Fatalf("code = %q, want %s", got, model.CodeTimeout)
	}
}

const winJSON = `{"os":{"caption":"Windows Server 2022","version":"10.0"},"cpu":{"percent_processor_time":30},"mem":{"total_kb":1000,"free_kb":400},"collected":["os","cpu","mem"]}`

func TestPseudoSSHWindowsCollect(t *testing.T) {
	var precheck bool
	var gotScript string
	srv, err := testutil.NewPseudoSSH(testutil.Options{
		Exec: func(cmd string, stdin []byte) (string, int) {
			switch {
			case strings.Contains(cmd, "exit 0"):
				precheck = true
				return "", 0
			case strings.Contains(cmd, "-Command -"):
				gotScript = string(stdin)
				return winJSON, 0
			}
			return "", 0
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	res, err := collectorFor(srv.Addr).Collect(ctx, hostFor(t, srv.Addr, model.OSWindows, "x"), []model.ItemKey{model.ItemCPUUsage, model.ItemMemUsage})
	if err != nil {
		t.Fatalf("collect: %v", err)
	}
	if !precheck {
		t.Fatal("缺少 PowerShell 预检")
	}
	if !strings.Contains(gotScript, "SipNative") {
		t.Fatalf("采集脚本未经 stdin 传入: %q", gotScript)
	}
	if !strings.Contains(res.Sections["win.json"], "percent_processor_time") {
		t.Fatalf("win.json = %q", res.Sections["win.json"])
	}
}

func TestPseudoSSHWindowsPrecheckFailure(t *testing.T) {
	srv, err := testutil.NewPseudoSSH(testutil.Options{
		Exec: func(cmd string, _ []byte) (string, int) {
			if strings.Contains(cmd, "exit 0") {
				return "", 1
			}
			return "", 0
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err = collectorFor(srv.Addr).Collect(ctx, hostFor(t, srv.Addr, model.OSWindows, "x"), []model.ItemKey{model.ItemCPUUsage})
	if got := codeOf(err); got != model.CodeWinNoSSHD {
		t.Fatalf("code = %q, want %s", got, model.CodeWinNoSSHD)
	}
}

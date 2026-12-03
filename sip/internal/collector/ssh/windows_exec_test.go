package ssh

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"sip/internal/collector/protocol"
	"sip/internal/model"
)

// 在 Windows 开发机本地执行渲染后的脚本，验证 Win32/.NET API 路径至少能产出合法 JSON。
// 真实 OpenSSH 的 NETWORK 令牌验证需要目标账号凭据，单独进行。
func TestRenderWindowsExecutesLocally(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows-only")
	}
	powershell, err := exec.LookPath("powershell")
	if err != nil {
		ps := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
		if _, statErr := os.Stat(ps); statErr != nil {
			t.Skip("powershell not found")
		}
		powershell = ps
	}

	script, err := RenderWindows([]model.ItemKey{
		model.ItemSysInfo, model.ItemCPUUsage, model.ItemMemUsage,
		model.ItemDiskUsage, model.ItemProcCount, model.ItemServiceState,
	}, []string{"C:"}, []string{"Winmgmt"}, 500*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "collect.ps1")
	if err := os.WriteFile(path, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, powershell, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", path)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("powershell failed: %v\nstderr=%s\nstdout=%s", err, stderr.String(), stdout.String())
	}

	payload, err := protocol.ParseWinJSON(bytes.TrimSpace(stdout.Bytes()))
	if err != nil {
		t.Fatalf("invalid JSON: %v\nstdout=%s\nstderr=%s", err, stdout.String(), stderr.String())
	}
	collected := map[string]bool{}
	for _, c := range payload.Collected {
		collected[c] = true
	}
	for _, key := range []string{"os", "cpu", "mem", "disk", "proc_count", "svc"} {
		if !collected[key] {
			t.Fatalf("%s not collected; errors=%v stdout=%s stderr=%s", key, payload.Errors, stdout.String(), stderr.String())
		}
	}
	if payload.CPU.PercentProcessorTime < 0 || payload.CPU.PercentProcessorTime > 100 {
		t.Fatalf("cpu = %v", payload.CPU.PercentProcessorTime)
	}
	if payload.Mem.TotalKB == 0 || payload.Mem.FreeKB > payload.Mem.TotalKB {
		t.Fatalf("mem = %#v", payload.Mem)
	}
	if len(payload.Disk) == 0 || payload.Disk[0].Size == 0 {
		t.Fatalf("disk = %#v", payload.Disk)
	}
	if payload.ProcCount <= 0 {
		t.Fatalf("proc_count = %d", payload.ProcCount)
	}
	if payload.Svc["Winmgmt"] == "" {
		t.Fatalf("svc = %#v", payload.Svc)
	}
	if strings.Contains(string(stdout.Bytes()), "Get-CimInstance") {
		t.Fatal("stdout should not mention CIM")
	}
}

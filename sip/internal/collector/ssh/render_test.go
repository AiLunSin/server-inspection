package ssh

import (
	"strings"
	"testing"
	"time"

	"sip/internal/model"
)

// 远端脚本必须是纯 LF：CR 会让 `sh -s` 在 `then`/`fi` 上报语法错误。
func TestRenderLinuxHasNoCR(t *testing.T) {
	script, err := RenderLinux([]model.ItemKey{model.ItemCPUUsage, model.ItemMemUsage}, nil, nil, 500*time.Millisecond)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if strings.ContainsRune(script, '\r') {
		t.Fatalf("渲染结果含 CR，远端 sh 会报语法错误:\n%q", script)
	}
}

// 未配置的采集项不应生成 section（spec 5.1.5）。
func TestRenderLinuxRespectsWant(t *testing.T) {
	script, err := RenderLinux([]model.ItemKey{model.ItemMemUsage}, nil, nil, 0)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if !strings.Contains(script, "proc.meminfo") {
		t.Fatalf("缺少 meminfo section:\n%s", script)
	}
	if strings.Contains(script, "proc.stat") {
		t.Fatalf("未请求 CPU 却生成了 proc.stat section:\n%s", script)
	}
}

func TestRenderLinuxFullSections(t *testing.T) {
	script, err := RenderLinux([]model.ItemKey{
		model.ItemSysInfo, model.ItemCPULoad, model.ItemCPUUsage, model.ItemMemUsage,
		model.ItemDiskUsage, model.ItemDiskInode, model.ItemDiskIO, model.ItemProcCount,
		model.ItemProcState, model.ItemServiceState,
	}, []string{"nginx"}, []string{"nginx"}, time.Second)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	for _, want := range []string{
		"sys.uname", "proc.loadavg", "proc.stat.1", "clock", "proc.meminfo",
		"df.usage", "df.inode", "proc.diskstats.1", "proc.diskstats.2",
		"proc.count", "unit:nginx", "proc:nginx", "head -n1", "sleep 1.00",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("脚本缺少 %q:\n%s", want, script)
		}
	}
}

func TestRenderLinuxNoSleepWithoutSampledItems(t *testing.T) {
	script, err := RenderLinux([]model.ItemKey{model.ItemDiskUsage}, nil, nil, 0)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if strings.Contains(script, "sleep ") {
		t.Fatalf("未请求 CPU/disk.io 不应 sleep:\n%s", script)
	}
}

// Windows 脚本经 cmd / stdin 交给 PowerShell 5.1，非 ASCII 会按 ANSI 解码：
// 注释行尾可能被解成续行符，把下一条语句并进注释（真实 sshd 上表现为服务项静默缺失）。
func TestRenderWindowsASCIIOnly(t *testing.T) {
	script, err := RenderWindows([]model.ItemKey{
		model.ItemSysInfo, model.ItemCPUUsage, model.ItemMemUsage,
		model.ItemDiskUsage, model.ItemProcCount, model.ItemServiceState,
	}, []string{"C:"}, []string{"Winmgmt", "Spooler"}, 500*time.Millisecond)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	for i, r := range script {
		if r > 127 {
			t.Fatalf("非 ASCII 字符 %q 位于偏移 %d，PowerShell 5.1 会按 ANSI 解码", r, i)
		}
	}
}

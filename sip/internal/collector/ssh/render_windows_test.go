package ssh

import (
	"strings"
	"testing"
	"time"

	"sip/internal/model"
)

// Windows 脚本同样必须是纯 LF，避免 PowerShell 解析异常。
func TestRenderWindowsHasNoCR(t *testing.T) {
	script, err := RenderWindows(
		[]model.ItemKey{model.ItemCPUUsage, model.ItemMemUsage, model.ItemDiskUsage, model.ItemServiceState},
		[]string{"C:", "D:"}, []string{"W3SVC", "MSSQLSERVER"},
		500*time.Millisecond,
	)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if strings.ContainsRune(script, '\r') {
		t.Fatalf("渲染结果含 CR:\n%q", script)
	}
	for _, want := range []string{
		"'C:'", "'D:'", "'W3SVC'", "'MSSQLSERVER'", "collected", "ConvertTo-Json",
		"GetSystemTimes", "GlobalMemoryStatusEx", "DriveInfo", "Start-Sleep -Milliseconds 500",
		"CategoryInfo.Category", "CurrentControlSet", "AccessDenied", "NotFound",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("脚本缺少 %q:\n%s", want, script)
		}
	}
	if strings.Contains(script, "Get-CimInstance") {
		t.Fatalf("Windows 脚本不应再依赖 CIM:\n%s", script)
	}
}

func TestRenderWindowsRespectsWant(t *testing.T) {
	script, err := RenderWindows([]model.ItemKey{model.ItemMemUsage}, []string{"C:"}, []string{"W3SVC"}, time.Second)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if !strings.Contains(script, "$out.mem") {
		t.Fatalf("缺少 mem 采集:\n%s", script)
	}
	for _, unwanted := range []string{"$out.cpu", "$out.disk", "$out.svc", "proc_count"} {
		if strings.Contains(script, unwanted) {
			t.Fatalf("未请求却生成了 %q:\n%s", unwanted, script)
		}
	}
}

func TestRenderWindowsEmptyLists(t *testing.T) {
	script, err := RenderWindows([]model.ItemKey{model.ItemDiskUsage, model.ItemServiceState}, nil, nil, time.Second)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if !strings.Contains(script, "$wanted = @()") || !strings.Contains(script, "$names = @()") {
		t.Fatalf("空列表应渲染为 @():\n%s", script)
	}

}

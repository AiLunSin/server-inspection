package ssh

import (
	"strings"
	"testing"
	"time"

	"sip/internal/model"
)

// 远端脚本必须是纯 LF：CR 会让 `sh -s` 在 `then`/`fi` 上报语法错误。
func TestRenderLinuxHasNoCR(t *testing.T) {
	script, err := RenderLinux([]model.ItemKey{model.ItemCPUUsage, model.ItemMemUsage}, 500*time.Millisecond)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if strings.ContainsRune(script, '\r') {
		t.Fatalf("渲染结果含 CR，远端 sh 会报语法错误:\n%q", script)
	}
}

// 未配置的采集项不应生成 section（spec 5.1.5）。
func TestRenderLinuxRespectsWant(t *testing.T) {
	script, err := RenderLinux([]model.ItemKey{model.ItemMemUsage}, 0)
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

package config

import (
	"strings"
	"testing"

	"sip/internal/model"
)

const validYAML = `
server: { listen: ":0" }
storage: { path: "x.db" }
logging: { level: info }
items: [cpu.usage, mem.usage]
hosts:
  - name: h1
    address: 127.0.0.1
    os_family: linux
    auth: { type: password, user: sip, password_env: TEST_HOST_PASS }
tasks:
  - id: t1
    name: 巡检
    interval: 5m
    targets: [h1]
    thresholds:
      cpu.usage: { warning: 70, critical: 90 }
`

func TestLoadBytesDefaults(t *testing.T) {
	loaded, err := LoadBytes([]byte(validYAML), "test.yaml")
	if err != nil {
		t.Fatal(err)
	}
	c := loaded.Config
	if c.Collect.Concurrency != 10 {
		t.Fatalf("concurrency = %d", c.Collect.Concurrency)
	}
	if c.Collect.ConnectTimeout.D().Seconds() != 3 {
		t.Fatalf("connect timeout = %v", c.Collect.ConnectTimeout.D())
	}
	if c.Hosts[0].Port != 22 {
		t.Fatalf("default port = %d", c.Hosts[0].Port)
	}
	if loaded.TaskItems(c.Tasks[0])[0] != model.ItemCPUUsage {
		t.Fatalf("task items fallback failed")
	}
}

func TestLoadBytesEnvOverride(t *testing.T) {
	t.Setenv("TEST_HOST_PASS", "injected-secret")
	loaded, err := LoadBytes([]byte(validYAML), "test.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Config.Hosts[0].Auth.Password != "injected-secret" {
		t.Fatalf("env override failed: %q", loaded.Config.Hosts[0].Auth.Password)
	}
}

func TestValidateMissingHosts(t *testing.T) {
	bad := strings.Replace(validYAML, "hosts:", "hosts_disabled:", 1)
	_, err := LoadBytes([]byte(bad), "test.yaml")
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), model.CodeConfigRequired) {
		t.Fatalf("want %s, got %v", model.CodeConfigRequired, err)
	}
}

func TestValidateInvalidInterval(t *testing.T) {
	bad := strings.Replace(validYAML, "interval: 5m", "interval: -1m", 1)
	_, err := LoadBytes([]byte(bad), "test.yaml")
	if err == nil || !strings.Contains(err.Error(), model.CodeConfigInvalid) {
		t.Fatalf("want invalid value error, got %v", err)
	}
}

func TestValidateUnknownTarget(t *testing.T) {
	bad := strings.Replace(validYAML, "targets: [h1]", "targets: [missing]", 1)
	_, err := LoadBytes([]byte(bad), "test.yaml")
	if err == nil || !strings.Contains(err.Error(), "目标主机不存在") {
		t.Fatalf("want target error, got %v", err)
	}
}

func TestValidateInjectionRejected(t *testing.T) {
	bad := strings.Replace(validYAML, "os_family: linux", "os_family: linux\n    disks: [\"/data; rm -rf /\"]", 1)
	_, err := LoadBytes([]byte(bad), "test.yaml")
	if err == nil {
		t.Fatal("expected injection rejection")
	}
}
func TestValidateWindowsDriveLetter(t *testing.T) {
	cfg := `
server: { listen: ":0" }
hosts:
  - name: win1
    address: 127.0.0.1
    os_family: windows
    auth: { type: password, user: sip, password_env: WIN_PASS }
    disks: ["C:", "D:\\"]
tasks:
  - id: t1
    name: 巡检
    interval: 5m
    targets: [win1]
`
	if _, err := LoadBytes([]byte(cfg), "test.yaml"); err != nil {
		t.Fatalf("windows drive letter rejected: %v", err)
	}
	bad := strings.Replace(cfg, `"D:\\"`, `"D:\\; rm"`, 1)
	if _, err := LoadBytes([]byte(bad), "test.yaml"); err == nil {
		t.Fatal("expected invalid windows disk rejection")
	}
}

package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// writeNotifyConfig 生成一份最小可用配置，只保留 Webhook 渠道。
func writeNotifyConfig(t *testing.T, webhookURL string) string {
	t.Helper()
	tpl := `hosts:
  - name: web-01
    address: 127.0.0.1
    os_family: linux
    auth: { type: key, user: sip, key_path: "/tmp/id_ed25519" }
tasks:
  - id: t1
    name: 测试任务
    interval: 1h
    targets: [web-01]
notify:
  webhook:
    url: "` + webhookURL + `"
`
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(tpl), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestNotifyTestExitCode 校验 `sip notify test` 的成败判定，
// 包括网关返回 HTTP 200 但 errcode 非 0 的情况。
func TestNotifyTestExitCode(t *testing.T) {
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok"}`))
	}))
	defer ok.Close()
	if code := notifyTest(writeNotifyConfig(t, ok.URL)); code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}

	rejected := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"errcode":40001,"errmsg":"invalid token"}`))
	}))
	defer rejected.Close()
	if code := notifyTest(writeNotifyConfig(t, rejected.URL)); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
}

func TestNotifyArgsUsage(t *testing.T) {
	if code := runNotify(nil); code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
	if code := runNotify([]string{"unknown"}); code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
}

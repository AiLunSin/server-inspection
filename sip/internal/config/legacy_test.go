package config

import (
	"testing"
	"time"
)

// T39：旧版配置（无 notify 新字段、无显式过期设置）应能加载并得到默认值。
func TestLegacyConfigDefaults(t *testing.T) {
	loaded, err := LoadBytes([]byte(validYAML), "legacy.yaml")
	if err != nil {
		t.Fatal(err)
	}
	cfg := loaded.Config
	if cfg.Notify.SuppressWindow.D() != 10*time.Minute {
		t.Fatalf("suppress_window = %v", cfg.Notify.SuppressWindow.D())
	}
	if cfg.Notify.RepeatInterval.D() != time.Hour {
		t.Fatalf("repeat_interval = %v", cfg.Notify.RepeatInterval.D())
	}
	if cfg.Auth.SessionTTL.D() != 12*time.Hour {
		t.Fatalf("session_ttl = %v", cfg.Auth.SessionTTL.D())
	}
	if cfg.Collect.Concurrency != 10 || cfg.Collect.Retry.Max != 3 {
		t.Fatalf("collect defaults = %#v", cfg.Collect)
	}
}

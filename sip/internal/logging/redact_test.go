package logging

import (
	"fmt"
	"strings"
	"testing"
)

func TestRedactAttrs(t *testing.T) {
	out := RedactAttrs("module", "test", "SMTP_PASSWORD", "secret123", "note", "SMTP_PASSWORD=abc", "ok", "value")
	joined := fmt.Sprint(out...)
	if strings.Contains(joined, "secret123") || strings.Contains(joined, "=abc") {
		t.Fatalf("sensitive value leaked: %v", joined)
	}
	if !strings.Contains(joined, "***") {
		t.Fatalf("expected masked marker, got %v", joined)
	}
}

func TestRedactString(t *testing.T) {
	got := RedactString("login failed SMTP_PASSWORD=hunter2 host=10.0.0.1")
	if strings.Contains(got, "hunter2") {
		t.Fatalf("password leaked: %s", got)
	}
	if !strings.Contains(got, "host=10.0.0.1") {
		t.Fatalf("non-sensitive content changed: %s", got)
	}
}

func TestIsSensitiveKey(t *testing.T) {
	for _, k := range []string{"SMTP_PASSWORD", "api_key", "Authorization", "master_key"} {
		if !IsSensitiveKey(k) {
			t.Fatalf("%s should be sensitive", k)
		}
	}
	for _, k := range []string{"host", "module", "status"} {
		if IsSensitiveKey(k) {
			t.Fatalf("%s should not be sensitive", k)
		}
	}
}

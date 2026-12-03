package smtp

import (
	"strings"
	"testing"
	"time"

	"sip/internal/notify"
)

func TestImplicitTLSPorts(t *testing.T) {
	for port, want := range map[int]bool{465: true, 994: true, 587: false, 25: false} {
		if got := implicitTLS(port); got != want {
			t.Fatalf("implicitTLS(%d) = %v, want %v", port, got, want)
		}
	}
}

func TestRenderMessage(t *testing.T) {
	n := notify.NewMessage("firing", "a1", "t1", "web-01", "cpu.usage", "", "cpu.usage",
		"critical", "firing", notify.Float(95.5), "critical>=90", time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC))
	msg := RenderMessage("sip@example.com", []string{"ops@example.com"}, n)
	for _, want := range []string{
		"From: sip@example.com", "To: ops@example.com",
		"Subject: [SIP][critical] web-01 cpu.usage",
		"事件: firing", "主机: web-01", "实测值: 95.50",
	} {
		if !strings.Contains(msg, want) {
			t.Fatalf("message missing %q:\n%s", want, msg)
		}
	}
	if strings.Contains(strings.ToLower(msg), "password") {
		t.Fatalf("message leaked credential-like text:\n%s", msg)
	}
}

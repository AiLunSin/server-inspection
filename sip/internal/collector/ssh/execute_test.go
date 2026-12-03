package ssh

import (
	"testing"

	"sip/internal/model"
)

func TestWindowsPrecheckError(t *testing.T) {
	got := windowsPrecheckError(model.ErrorForKind(model.KindUnreachable, "powershell not found"))
	ce, ok := got.(*model.CollectError)
	if !ok || ce.Code != model.CodeWinNoSSHD {
		t.Fatalf("want %s, got %v", model.CodeWinNoSSHD, got)
	}

	timeout := model.ErrorForKind(model.KindTimeout, "deadline exceeded")
	got = windowsPrecheckError(timeout)
	ce, ok = got.(*model.CollectError)
	if !ok || ce.Code != model.CodeTimeout {
		t.Fatalf("timeout should stay timeout, got %v", got)
	}
}

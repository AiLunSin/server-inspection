package webhook

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"sip/internal/notify"
)

func TestSendWithHMAC(t *testing.T) {
	var gotBody []byte
	var gotSig, gotEvent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotBody, _ = io.ReadAll(r.Body)
		gotSig = r.Header.Get("X-Sip-Signature")
		gotEvent = r.Header.Get("X-Sip-Event")
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()

	wh := New(srv.URL, "topsecret", map[string]string{"X-Test": "1"})
	n := notify.NewMessage("firing", "a1", "t1", "h1", "cpu.usage", "", "cpu.usage",
		"critical", "firing", notify.Float(95), "critical>=90", time.Now())
	if err := wh.Send(context.Background(), n); err != nil {
		t.Fatalf("send: %v", err)
	}

	mac := hmac.New(sha256.New, []byte("topsecret"))
	_, _ = mac.Write(gotBody)
	want := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if gotSig != want {
		t.Fatalf("signature = %q, want %q", gotSig, want)
	}
	if gotEvent != "firing" {
		t.Fatalf("event = %q", gotEvent)
	}
	if strings.Contains(strings.ToLower(string(gotBody)), "password") {
		t.Fatalf("body contains credential-like field: %s", gotBody)
	}
	var decoded notify.Notification
	if err := json.Unmarshal(gotBody, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.HostID != "h1" || decoded.Value == nil || *decoded.Value != 95 {
		t.Fatalf("decoded = %#v", decoded)
	}
}

func TestSendNon2xx(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("gateway down"))
	}))
	defer srv.Close()
	wh := New(srv.URL, "", nil)
	err := wh.Send(context.Background(), notify.Notification{})
	if err == nil {
		t.Fatal("expected error on 500")
	}
	if !strings.Contains(err.Error(), "gateway down") {
		t.Fatalf("error should carry response snippet: %v", err)
	}
}

// 部分 IM 机器人网关返回 HTTP 200 + errcode，必须按失败处理。
func TestSendErrcodeInBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"errcode":40001,"errmsg":"invalid access_token"}`))
	}))
	defer srv.Close()
	err := New(srv.URL, "", nil).Send(context.Background(), notify.Notification{})
	if err == nil || !strings.Contains(err.Error(), "40001") || !strings.Contains(err.Error(), "invalid access_token") {
		t.Fatalf("err = %v, want errcode 40001 with errmsg", err)
	}
}

func TestSendErrcodeZero(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok"}`))
	}))
	defer srv.Close()
	if err := New(srv.URL, "", nil).Send(context.Background(), notify.Notification{}); err != nil {
		t.Fatalf("errcode=0 should succeed: %v", err)
	}
}

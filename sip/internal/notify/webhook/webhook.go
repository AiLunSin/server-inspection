package webhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"sip/internal/notify"
)

// maxRespBody 读取响应体的上限，用于错误诊断。
const maxRespBody = 4096

// snippet 截断响应内容，避免错误信息过长或跨行污染日志。
func snippet(s string, limit int) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) > limit {
		return string(r[:limit]) + "…"
	}
	return s
}

// Webhook 通过 HTTP POST 推送 JSON，可选 HMAC-SHA256 签名。
type Webhook struct {
	URL     string
	Secret  string
	Headers map[string]string
	Client  *http.Client
}

// New 创建 Webhook 渠道。
func New(url, secret string, headers map[string]string) *Webhook {
	return &Webhook{URL: url, Secret: secret, Headers: headers, Client: &http.Client{Timeout: 10 * time.Second}}
}

// Name 渠道名称。
func (w *Webhook) Name() string { return "webhook" }

// Send 推送一条通知。
func (w *Webhook) Send(ctx context.Context, n notify.Notification) error {
	body, err := json.Marshal(n)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Sip-Event", n.Event)
	for k, v := range w.Headers {
		req.Header.Set(k, v)
	}
	if w.Secret != "" {
		mac := hmac.New(sha256.New, []byte(w.Secret))
		_, _ = mac.Write(body)
		req.Header.Set("X-Sip-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	}
	resp, err := w.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, maxRespBody))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("webhook status %d: %s", resp.StatusCode, snippet(string(respBody), 200))
	}
	// 企业微信/钉钉等网关用 HTTP 200 + errcode 表达失败，只看状态码会误判成功。
	var env struct {
		Errcode *int   `json:"errcode"`
		Errmsg  string `json:"errmsg"`
	}
	if err := json.Unmarshal(respBody, &env); err == nil && env.Errcode != nil && *env.Errcode != 0 {
		return fmt.Errorf("webhook errcode %d: %s", *env.Errcode, snippet(env.Errmsg, 200))
	}
	return nil
}

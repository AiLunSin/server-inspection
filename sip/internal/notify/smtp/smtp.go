package smtp

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/smtp"
	"strconv"
	"strings"
	"time"

	"sip/internal/notify"
)

// Mailer 是 SMTP 通知渠道：465/994 implicit TLS，587/25 可选 STARTTLS。
type Mailer struct {
	Host     string
	Port     int
	StartTLS bool
	Username string
	Password string
	From     string
	To       []string
	Timeout  time.Duration
}

// Name 渠道名称。
func (m *Mailer) Name() string { return "smtp" }

// implicitTLS 判断端口是否使用隐式 TLS：465（SMTPS）与企业邮常见的 994。
func implicitTLS(port int) bool { return port == 465 || port == 994 }

// Send 投递一封告警邮件。
func (m *Mailer) Send(ctx context.Context, n notify.Notification) error {
	port := m.Port
	if port == 0 {
		port = 25
	}
	timeout := m.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	addr := net.JoinHostPort(m.Host, strconv.Itoa(port))
	tlsCfg := &tls.Config{ServerName: m.Host}

	dialer := &net.Dialer{Timeout: timeout}
	var conn net.Conn
	var err error
	implicit := implicitTLS(port)
	if implicit {
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, tlsCfg)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return err
	}
	_ = conn.SetDeadline(time.Now().Add(timeout))

	client, err := smtp.NewClient(conn, m.Host)
	if err != nil {
		_ = conn.Close()
		return err
	}
	defer client.Close()

	if m.StartTLS && !implicit {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(tlsCfg); err != nil {
				return err
			}
		}
	}
	if m.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", m.Username, m.Password, m.Host)); err != nil {
			return err
		}
	}
	if err := client.Mail(m.From); err != nil {
		return err
	}
	for _, to := range m.To {
		if err := client.Rcpt(to); err != nil {
			return err
		}
	}
	wc, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := wc.Write([]byte(RenderMessage(m.From, m.To, n))); err != nil {
		_ = wc.Close()
		return err
	}
	if err := wc.Close(); err != nil {
		return err
	}
	return client.Quit()
}

// RenderMessage 生成邮件正文（不含任何凭据）。
func RenderMessage(from string, to []string, n notify.Notification) string {
	var b strings.Builder
	b.WriteString("From: " + from + "\r\n")
	b.WriteString("To: " + strings.Join(to, ", ") + "\r\n")
	b.WriteString("Subject: [SIP][" + n.Level + "] " + n.HostID + " " + n.ItemKey + "\r\n")
	b.WriteString("Date: " + n.Time.Format(time.RFC1123Z) + "\r\n")
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=UTF-8\r\n\r\n")
	b.WriteString("事件: " + n.Event + "\r\n")
	b.WriteString("任务: " + n.TaskID + "\r\n")
	b.WriteString("主机: " + n.HostID + "\r\n")
	b.WriteString("采集项: " + n.ItemKey)
	if n.Instance != "" {
		b.WriteString(" (" + n.Instance + ")")
	}
	b.WriteString("\r\n")
	b.WriteString("级别: " + n.Level + "\r\n")
	if n.Value != nil {
		b.WriteString(fmt.Sprintf("实测值: %.2f\r\n", *n.Value))
	} else {
		b.WriteString("实测值: —（" + n.SampleStatus + "）\r\n")
	}
	b.WriteString("阈值: " + n.Threshold + "\r\n")
	b.WriteString("时间: " + n.Time.Format(time.RFC3339) + "\r\n")
	return b.String()
}

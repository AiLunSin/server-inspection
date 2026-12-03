package ssh

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	gossh "golang.org/x/crypto/ssh"

	"sip/internal/collector"
	"sip/internal/collector/protocol"
	"sip/internal/model"
)

// Collector 基于 x/crypto/ssh 的只读拉取实现（一期唯一通道）。
type Collector struct {
	cfg    model.CollectConfig
	policy HostKeyPolicy
	now    func() time.Time
}

// New 创建 SSH 采集器。
func New(cfg model.CollectConfig, policy HostKeyPolicy) *Collector {
	if policy.Known == nil {
		policy.Known = map[string]string{}
	}
	return &Collector{cfg: cfg, policy: policy, now: time.Now}
}

// Name 通道名称。
func (c *Collector) Name() string { return "ssh" }

func (c *Collector) dial(ctx context.Context, h model.Host) (*gossh.Client, error) {
	cc, err := BuildClientConfig(h, c.cfg, c.policy)
	if err != nil {
		return nil, err
	}
	addr := net.JoinHostPort(h.Address, strconv.Itoa(h.EffectivePort()))
	client, err := gossh.Dial("tcp", addr, cc)
	if err != nil {
		return nil, classify(err)
	}
	return client, nil
}

// Probe 识别 OS 家族与内核版本。
func (c *Collector) Probe(ctx context.Context, h model.Host) (model.HostInfo, error) {
	client, err := c.dial(ctx, h)
	if err != nil {
		return model.HostInfo{}, err
	}
	defer client.Close()

	if h.OSFamily == model.OSWindows {
		cmd := "powershell -NoProfile -NonInteractive -Command \"[Environment]::OSVersion.VersionString\""
		if _, err := c.output(ctx, client, cmd); err != nil {
			return model.HostInfo{}, model.ErrorForKind(model.KindWinNoSSHD, "Windows 主机未启用 OpenSSH Server 或 PowerShell 不可用")
		}
		return model.HostInfo{Family: model.OSWindows}, nil
	}
	out, err := c.output(ctx, client, "uname -s; uname -r")
	if err != nil {
		return model.HostInfo{}, err
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	info := model.HostInfo{Family: model.OSLinux}
	if len(lines) > 0 {
		switch strings.TrimSpace(lines[0]) {
		case "Linux":
		default:
			return model.HostInfo{}, model.ErrorForKind(model.KindOSUnsupported, "不支持的目标操作系统: "+strings.TrimSpace(lines[0]))
		}
	}
	if len(lines) > 1 {
		info.Kernel = strings.TrimSpace(lines[1])
	}
	return info, nil
}

// Collect 执行一次只读取数，返回原始 section。
func (c *Collector) Collect(ctx context.Context, h model.Host, want []model.ItemKey) (collector.CollectResult, error) {
	start := c.now()
	res := collector.CollectResult{}
	client, err := c.dial(ctx, h)
	if err != nil {
		res.Elapsed = c.now().Sub(start)
		return res, err
	}
	defer client.Close()

	out, err := c.collectFor(ctx, client, h, want)
	if err != nil {
		res.Elapsed = c.now().Sub(start)
		return res, err
	}
	if h.OSFamily == model.OSWindows {
		// Windows 走 JSON，不经过行协议。
		res.Sections = map[string]string{"win.json": string(bytes.TrimSpace(out))}
		res.Elapsed = c.now().Sub(start)
		return res, nil
	}
	sections, perr := protocol.ParseSections(string(out))
	if perr != nil {
		res.Elapsed = c.now().Sub(start)
		return res, model.ErrorForKind(model.KindBadData, perr.Error())
	}
	res.Sections = sections
	res.Elapsed = c.now().Sub(start)
	return res, nil
}

func (c *Collector) collectFor(ctx context.Context, client *gossh.Client, h model.Host, want []model.ItemKey) ([]byte, error) {
	if h.OSFamily == model.OSWindows {
		// sshd 预检：同一连接上先确认 PowerShell 可用，失败给出明确错误码（T19）。
		if _, err := c.output(ctx, client, `powershell -NoProfile -NonInteractive -Command "exit 0"`); err != nil {
			return nil, windowsPrecheckError(err)
		}
		script, err := RenderWindows(want, h.Disks, h.Services, c.cfg.CPUSampleGap.D())
		if err != nil {
			return nil, model.ErrorForKind(model.KindBadData, err.Error())
		}
		// 脚本经 stdin 传入：Win32-OpenSSH 经 cmd 执行，命令行上限 8191，
		// -EncodedCommand 的 base64 会超限（"命令行太长"）。
		out, err := c.runStdin(ctx, client, "powershell -NoProfile -NonInteractive -Command -", script)
		if err != nil {
			return nil, windowsPrecheckError(err)
		}
		out = bytes.TrimSpace(bytes.TrimPrefix(out, []byte{0xEF, 0xBB, 0xBF}))
		if !json.Valid(out) {
			return nil, model.ErrorForKind(model.KindBadData, "windows payload is not valid JSON")
		}
		return out, nil
	}
	script, err := RenderLinux(want, h.Services, h.Processes, c.cfg.CPUSampleGap.D())
	if err != nil {
		return nil, model.ErrorForKind(model.KindBadData, err.Error())
	}
	return c.runStdin(ctx, client, "sh -s", script)
}

func (c *Collector) output(ctx context.Context, client *gossh.Client, cmd string) ([]byte, error) {
	sess, err := client.NewSession()
	if err != nil {
		return nil, classify(err)
	}
	defer sess.Close()

	type result struct {
		out []byte
		err error
	}
	ch := make(chan result, 1)
	go func() {
		out, err := sess.Output(cmd)
		ch <- result{out: out, err: err}
	}()
	select {
	case r := <-ch:
		if r.err != nil {
			return nil, classify(r.err)
		}
		return r.out, nil
	case <-ctx.Done():
		_ = sess.Close()
		_ = client.Close()
		return nil, model.ErrorForKind(model.KindTimeout, ctx.Err().Error())
	}
}

func (c *Collector) runStdin(ctx context.Context, client *gossh.Client, cmd, stdin string) ([]byte, error) {
	sess, err := client.NewSession()
	if err != nil {
		return nil, classify(err)
	}
	defer sess.Close()

	var stdout, stderr bytes.Buffer
	sess.Stdin = strings.NewReader(stdin)
	sess.Stdout = &stdout
	sess.Stderr = &stderr

	ch := make(chan error, 1)
	go func() { ch <- sess.Run(cmd) }()
	select {
	case err := <-ch:
		if err != nil {
			return nil, classifyRun(err, stderr.String())
		}
		return stdout.Bytes(), nil
	case <-ctx.Done():
		_ = sess.Close()
		_ = client.Close()
		return nil, model.ErrorForKind(model.KindTimeout, ctx.Err().Error())
	}
}

// EncodePowerShell 生成 `-EncodedCommand` 所需的 base64(UTF-16LE)（design §5.4）。
func EncodePowerShell(script string) string {
	units := utf16.Encode([]rune(script))
	buf := make([]byte, 0, len(units)*2)
	for _, u := range units {
		buf = append(buf, byte(u), byte(u>>8))
	}
	return base64.StdEncoding.EncodeToString(buf)
}

func classify(err error) error {
	if err == nil {
		return nil
	}
	if ce, ok := err.(*model.CollectError); ok {
		return ce
	}
	s := strings.ToLower(err.Error())
	switch {
	case strings.Contains(s, "host key") || strings.Contains(s, "fingerprint") || strings.Contains(s, "knownhosts"):
		return model.ErrorForKind(model.KindHostKeyMismatch, err.Error())
	case strings.Contains(s, "unable to authenticate") || strings.Contains(s, "no supported methods") || strings.Contains(s, "auth"):
		return model.ErrorForKind(model.KindAuth, err.Error())
	case strings.Contains(s, "permission denied"):
		return model.ErrorForKind(model.KindPermission, err.Error())
	case strings.Contains(s, "timeout") || strings.Contains(s, "deadline"):
		return model.ErrorForKind(model.KindTimeout, err.Error())
	default:
		return model.ErrorForKind(model.KindUnreachable, err.Error())
	}
}

func classifyRun(err error, stderr string) error {
	detail := err.Error()
	if strings.TrimSpace(stderr) != "" {
		detail = fmt.Sprintf("%s: %s", detail, strings.TrimSpace(stderr))
	}
	return classify(fmt.Errorf("%s", detail))
}

// windowsPrecheckError 把 PowerShell 不可用映射为 E_WIN_NO_SSHD，超时保持原分类。
func windowsPrecheckError(err error) error {
	var ce *model.CollectError
	if errors.As(err, &ce) && ce.Kind == model.KindTimeout {
		return err
	}
	return model.ErrorForKind(model.KindWinNoSSHD, "Windows 主机未启用 OpenSSH Server 或 PowerShell 不可用")
}

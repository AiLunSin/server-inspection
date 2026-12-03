package testutil

import (
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"

	gossh "golang.org/x/crypto/ssh"
)

// ExecFunc 处理一次 exec 请求，返回 stdout 与退出码。
type ExecFunc func(cmd string, stdin []byte) (stdout string, exitCode int)

// Options 伪 SSH 服务参数。
type Options struct {
	// Password 非空时要求口令登录；为空则 NoClientAuth。
	Password string
	Exec     ExecFunc
}

// PseudoSSH 是进程内 SSH 服务，用于采集异常分类与重试测试（T36）。
type PseudoSSH struct {
	Addr string

	listener net.Listener
	config   *gossh.ServerConfig
	exec     ExecFunc

	mu     sync.Mutex
	conns  map[net.Conn]struct{}
	cmds   []string
	closed bool
}

// NewPseudoSSH 启动监听在 127.0.0.1 随机端口的伪 SSH 服务。
func NewPseudoSSH(opt Options) (*PseudoSSH, error) {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	signer, err := gossh.NewSignerFromKey(priv)
	if err != nil {
		return nil, err
	}
	cfg := &gossh.ServerConfig{}
	cfg.AddHostKey(signer)
	if opt.Password == "" {
		cfg.NoClientAuth = true
	} else {
		want := opt.Password
		cfg.PasswordCallback = func(_ gossh.ConnMetadata, pass []byte) (*gossh.Permissions, error) {
			if string(pass) == want {
				return nil, nil
			}
			return nil, fmt.Errorf("password rejected")
		}
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	exec := opt.Exec
	if exec == nil {
		exec = func(string, []byte) (string, int) { return "", 0 }
	}
	s := &PseudoSSH{
		Addr:     l.Addr().String(),
		listener: l,
		config:   cfg,
		exec:     exec,
		conns:    map[net.Conn]struct{}{},
	}
	go s.serve()
	return s, nil
}

// Commands 返回已收到的 exec 命令快照。
func (s *PseudoSSH) Commands() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.cmds...)
}

// Close 关闭监听与所有连接。
func (s *PseudoSSH) Close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	conns := make([]net.Conn, 0, len(s.conns))
	for c := range s.conns {
		conns = append(conns, c)
	}
	s.mu.Unlock()

	_ = s.listener.Close()
	for _, c := range conns {
		_ = c.Close()
	}
}

func (s *PseudoSSH) serve() {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return
		}
		s.mu.Lock()
		s.conns[conn] = struct{}{}
		s.mu.Unlock()
		go s.handleConn(conn)
	}
}

func (s *PseudoSSH) handleConn(nc net.Conn) {
	defer func() {
		_ = nc.Close()
		s.mu.Lock()
		delete(s.conns, nc)
		s.mu.Unlock()
	}()

	sconn, chans, reqs, err := gossh.NewServerConn(nc, s.config)
	if err != nil {
		return
	}
	defer sconn.Close()
	go gossh.DiscardRequests(reqs)

	for newCh := range chans {
		if newCh.ChannelType() != "session" {
			_ = newCh.Reject(gossh.UnknownChannelType, "only session supported")
			continue
		}
		ch, chReqs, err := newCh.Accept()
		if err != nil {
			continue
		}
		go s.handleSession(ch, chReqs)
	}
}

func (s *PseudoSSH) handleSession(ch gossh.Channel, reqs <-chan *gossh.Request) {
	defer ch.Close()
	for req := range reqs {
		switch req.Type {
		case "exec":
			_ = req.Reply(true, nil)
			cmd := ""
			if len(req.Payload) > 4 {
				cmd = string(req.Payload[4:])
			}
			s.mu.Lock()
			s.cmds = append(s.cmds, cmd)
			s.mu.Unlock()

			var stdin []byte
			// `sh -s` / `powershell -Command -` 会把脚本从 stdin 送入；其余命令不读 stdin（避免阻塞）。
			if strings.Contains(cmd, "sh -s") || strings.Contains(cmd, "-Command -") {
				stdin, _ = io.ReadAll(ch)
			}
			out, exit := s.exec(cmd, stdin)
			_, _ = io.WriteString(ch, out)
			_, _ = ch.SendRequest("exit-status", false, gossh.Marshal(struct{ Status uint32 }{uint32(exit)}))
			return
		case "pty-req", "env", "window-change":
			_ = req.Reply(true, nil)
		default:
			_ = req.Reply(false, nil)
		}
	}
}

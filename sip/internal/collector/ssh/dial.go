package ssh

import (
	"fmt"
	"os"
	"time"

	"golang.org/x/crypto/ssh"

	"sip/internal/model"
)

// BuildClientConfig 组装 SSH 客户端配置；凭据只在内存中短时持有（ADR-003）。
func BuildClientConfig(h model.Host, cfg model.CollectConfig, policy HostKeyPolicy) (*ssh.ClientConfig, error) {
	var methods []ssh.AuthMethod
	switch h.Auth.Type {
	case "password":
		if h.Auth.Password == "" {
			return nil, model.ErrorForKind(model.KindAuth, fmt.Sprintf("主机 %s 口令未通过环境变量注入", h.Name))
		}
		methods = append(methods, ssh.Password(h.Auth.Password))
	default:
		keyPath := h.Auth.KeyPath
		if keyPath == "" {
			keyPath = "~/.ssh/id_ed25519"
		}
		raw, err := os.ReadFile(ExpandHome(keyPath))
		if err != nil {
			return nil, model.ErrorForKind(model.KindAuth, fmt.Sprintf("主机 %s 私钥读取失败: %v", h.Name, err))
		}
		signer, err := ssh.ParsePrivateKey(raw)
		if err != nil {
			return nil, model.ErrorForKind(model.KindAuth, fmt.Sprintf("主机 %s 私钥解析失败: %v", h.Name, err))
		}
		methods = append(methods, ssh.PublicKeys(signer))
	}
	user := h.Auth.User
	if user == "" {
		user = "root"
	}
	cb, err := policy.Callback(h.ID())
	if err != nil {
		return nil, err
	}
	timeout := cfg.ConnectTimeout.D()
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	return &ssh.ClientConfig{
		User:            user,
		Auth:            methods,
		HostKeyCallback: cb,
		Timeout:         timeout,
	}, nil
}

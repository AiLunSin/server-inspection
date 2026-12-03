package ssh

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"

	"sip/internal/model"
)

// HostKeyPolicy 控制 Host Key 校验（技术方案 §5.7）。
// 默认 strict：known_hosts 文件优先，其次 TOFU（首次记录、后续比对）。
type HostKeyPolicy struct {
	KnownHostsPath string
	Insecure       bool
	Known          map[string]string
	Remember       func(hostID, keyType, fingerprint string) error
}

// Callback 返回指定主机的 HostKeyCallback。
func (p HostKeyPolicy) Callback(hostID string) (ssh.HostKeyCallback, error) {
	if p.Insecure {
		return ssh.InsecureIgnoreHostKey(), nil
	}
	if p.KnownHostsPath != "" {
		path := ExpandHome(p.KnownHostsPath)
		if _, err := os.Stat(path); err == nil {
			return knownhosts.New(path)
		}
	}
	return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		fp := ssh.FingerprintSHA256(key)
		if expected := p.Known[hostID]; expected != "" {
			if expected != fp {
				return fmt.Errorf("%s: host %s fingerprint changed (%s != %s)",
					model.CodeHostKeyMismatch, hostID, fp, expected)
			}
			return nil
		}
		if p.Remember != nil {
			if err := p.Remember(hostID, key.Type(), fp); err != nil {
				return err
			}
		}
		return nil
	}, nil
}

// ExpandHome 展开 ~ 路径。
func ExpandHome(path string) string {
	if path == "" {
		return ""
	}
	if strings.HasPrefix(path, "~/") || strings.HasPrefix(path, "~\\") {
		home, err := os.UserHomeDir()
		if err == nil {
			return filepath.Join(home, path[2:])
		}
	}
	return path
}

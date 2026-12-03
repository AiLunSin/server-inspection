package model

// HostAuth 主机访问方式（一期凭据不落库：key_path + *_env，见 ADR-003）。
type HostAuth struct {
	Type        string `yaml:"type"`
	User        string `yaml:"user"`
	KeyPath     string `yaml:"key_path"`
	PasswordEnv string `yaml:"password_env"`
	// Password 仅运行时从环境变量注入，不参与序列化、不落库。
	Password string `yaml:"-"`
}

// Host 被巡检主机（spec 6.1）。
type Host struct {
	Name      string   `yaml:"name"`
	Address   string   `yaml:"address"`
	Port      int      `yaml:"port"`
	OSFamily  OSFamily `yaml:"os_family"`
	Auth      HostAuth `yaml:"auth"`
	Disks     []string `yaml:"disks"`
	Services  []string `yaml:"services"`
	Processes []string `yaml:"processes"`
	Tags      []string `yaml:"tags"`
	Enabled   *bool    `yaml:"enabled"`
}

// ID 主机稳定标识（一期用名称，spec 6.1-1）。
func (h Host) ID() string { return h.Name }

// IsEnabled 默认启用。
func (h Host) IsEnabled() bool { return h.Enabled == nil || *h.Enabled }

// EffectivePort 缺省 22。
func (h Host) EffectivePort() int {
	if h.Port <= 0 {
		return 22
	}
	return h.Port
}

// HostInfo 探活结果。
type HostInfo struct {
	Family  OSFamily
	Version string
	Kernel  string
}

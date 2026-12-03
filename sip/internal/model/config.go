package model

// ServerConfig HTTP 服务配置。
type ServerConfig struct {
	Listen     string    `yaml:"listen"`
	TLS        TLSConfig `yaml:"tls"`
	TrustProxy bool      `yaml:"trust_proxy"`
}

// TLSConfig 平台自身 TLS。
type TLSConfig struct {
	Enabled bool   `yaml:"enabled"`
	Cert    string `yaml:"cert"`
	Key     string `yaml:"key"`
}

// AuthSettings 登录会话配置。
type AuthSettings struct {
	SessionTTL Duration `yaml:"session_ttl"`
}

// Retention 数据保留策略。
type Retention struct {
	DetailDays int `yaml:"detail_days"`
	RollupDays int `yaml:"rollup_days"`
}

// StorageConfig 存储配置。
type StorageConfig struct {
	Path      string    `yaml:"path"`
	Retention Retention `yaml:"retention"`
}

// LoggingConfig 日志配置（spec 4.4.4）。
type LoggingConfig struct {
	Level string `yaml:"level"`
}

// RetryConfig 重试策略。
type RetryConfig struct {
	Max     int        `yaml:"max"`
	Backoff []Duration `yaml:"backoff"`
}

// SSHConfig SSH 采集配置。
type SSHConfig struct {
	KnownHosts            string `yaml:"known_hosts"`
	InsecureIgnoreHostKey bool   `yaml:"insecure_ignore_host_key"`
}

// CollectConfig 采集配置。
type CollectConfig struct {
	Concurrency    int         `yaml:"concurrency"`
	ConnectTimeout Duration    `yaml:"connect_timeout"`
	CommandTimeout Duration    `yaml:"command_timeout"`
	HostBudget     Duration    `yaml:"host_budget"`
	CPUSampleGap   Duration    `yaml:"cpu_sample_gap"`
	Retry          RetryConfig `yaml:"retry"`
	SSH            SSHConfig   `yaml:"ssh"`
}

// WebhookConfig Webhook 通知渠道。
type WebhookConfig struct {
	URL       string            `yaml:"url"`
	SecretEnv string            `yaml:"secret_env"`
	Headers   map[string]string `yaml:"headers"`
	// Secret 仅运行时从环境变量注入。
	Secret string `yaml:"-"`
}

// SMTPConfig 邮件通知渠道。
type SMTPConfig struct {
	Host        string   `yaml:"host"`
	Port        int      `yaml:"port"`
	StartTLS    bool     `yaml:"starttls"`
	Username    string   `yaml:"username"`
	From        string   `yaml:"from"`
	To          []string `yaml:"to"`
	PasswordEnv string   `yaml:"password_env"`
	// Password 仅运行时从环境变量注入。
	Password string `yaml:"-"`
}

// NotifyConfig 通知渠道集合。
type NotifyConfig struct {
	Webhook        *WebhookConfig `yaml:"webhook"`
	SMTP           *SMTPConfig    `yaml:"smtp"`
	SuppressWindow Duration       `yaml:"suppress_window"`
	RepeatInterval Duration       `yaml:"repeat_interval"`
}

// Config 是 YAML 唯一配置源（ADR-003）。
type Config struct {
	Server  ServerConfig  `yaml:"server"`
	Auth    AuthSettings  `yaml:"auth"`
	Storage StorageConfig `yaml:"storage"`
	Logging LoggingConfig `yaml:"logging"`
	Collect CollectConfig `yaml:"collect"`
	Items   []ItemKey     `yaml:"items"`
	Hosts   []Host        `yaml:"hosts"`
	Tasks   []Task        `yaml:"tasks"`
	Notify  NotifyConfig  `yaml:"notify"`
}

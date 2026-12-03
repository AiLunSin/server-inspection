package config

import (
	"os"
	"time"

	"sip/internal/model"

	"gopkg.in/yaml.v3"
)

// Load 读取 YAML、填充默认值、校验并解析环境变量注入的敏感项。
func Load(path string) (*Loaded, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, &ConfigError{Code: model.CodeConfigMissing, File: path, Detail: err.Error()}
	}
	var cfg model.Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, &ConfigError{Code: model.CodeConfigSyntax, File: path, Detail: err.Error()}
	}
	applyDefaults(&cfg)
	if err := Validate(&cfg); err != nil {
		return nil, err
	}
	resolveEnv(&cfg)
	idx := Index{HostByName: map[string]model.Host{}, TaskByID: map[string]model.Task{}}
	for _, h := range cfg.Hosts {
		idx.HostByName[h.Name] = h
	}
	for _, t := range cfg.Tasks {
		idx.TaskByID[t.ID] = t
	}
	return &Loaded{Config: cfg, Path: path, Index: idx}, nil
}

// LoadBytes 供测试与内嵌配置使用。
func LoadBytes(data []byte, path string) (*Loaded, error) {
	var cfg model.Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, &ConfigError{Code: model.CodeConfigSyntax, File: path, Detail: err.Error()}
	}
	applyDefaults(&cfg)
	if err := Validate(&cfg); err != nil {
		return nil, err
	}
	resolveEnv(&cfg)
	idx := Index{HostByName: map[string]model.Host{}, TaskByID: map[string]model.Task{}}
	for _, h := range cfg.Hosts {
		idx.HostByName[h.Name] = h
	}
	for _, t := range cfg.Tasks {
		idx.TaskByID[t.ID] = t
	}
	return &Loaded{Config: cfg, Path: path, Index: idx}, nil
}

func applyDefaults(cfg *model.Config) {
	if cfg.Server.Listen == "" {
		cfg.Server.Listen = ":8080"
	}
	if cfg.Auth.SessionTTL == 0 {
		cfg.Auth.SessionTTL = model.Duration(12 * time.Hour)
	}
	if cfg.Storage.Path == "" {
		cfg.Storage.Path = "./data/sip.db"
	}
	if cfg.Storage.Retention.DetailDays == 0 {
		cfg.Storage.Retention.DetailDays = 30
	}
	if cfg.Storage.Retention.RollupDays == 0 {
		cfg.Storage.Retention.RollupDays = 365
	}
	if cfg.Logging.Level == "" {
		cfg.Logging.Level = "info"
	}
	c := &cfg.Collect
	if c.Concurrency == 0 {
		c.Concurrency = 10
	}
	if c.ConnectTimeout == 0 {
		c.ConnectTimeout = model.Duration(3 * time.Second)
	}
	if c.CommandTimeout == 0 {
		c.CommandTimeout = model.Duration(4 * time.Second)
	}
	if c.HostBudget == 0 {
		c.HostBudget = model.Duration(5 * time.Second)
	}
	if c.CPUSampleGap == 0 {
		c.CPUSampleGap = model.Duration(500 * time.Millisecond)
	}
	if c.Retry.Max == 0 {
		c.Retry.Max = 3
	}
	if cfg.Notify.SuppressWindow == 0 {
		cfg.Notify.SuppressWindow = model.Duration(10 * time.Minute)
	}
	if cfg.Notify.RepeatInterval == 0 {
		cfg.Notify.RepeatInterval = model.Duration(time.Hour)
	}
	if len(c.Retry.Backoff) == 0 {
		c.Retry.Backoff = []model.Duration{
			model.Duration(time.Second),
			model.Duration(2 * time.Second),
			model.Duration(4 * time.Second),
		}
	}
	for i := range cfg.Hosts {
		h := &cfg.Hosts[i]
		if h.Port <= 0 {
			h.Port = 22
		}
		if h.OSFamily == "" {
			h.OSFamily = model.OSLinux
		}
	}
}

func resolveEnv(cfg *model.Config) {
	for i := range cfg.Hosts {
		a := &cfg.Hosts[i].Auth
		if a.PasswordEnv != "" {
			a.Password = os.Getenv(a.PasswordEnv)
		}
	}
	if cfg.Notify.Webhook != nil && cfg.Notify.Webhook.SecretEnv != "" {
		cfg.Notify.Webhook.Secret = os.Getenv(cfg.Notify.Webhook.SecretEnv)
	}
	if cfg.Notify.SMTP != nil && cfg.Notify.SMTP.PasswordEnv != "" {
		cfg.Notify.SMTP.Password = os.Getenv(cfg.Notify.SMTP.PasswordEnv)
	}
}

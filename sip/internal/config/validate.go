package config

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"sip/internal/model"
)

var (
	diskRe     = regexp.MustCompile(`^/[A-Za-z0-9._/-]{0,255}$`)
	winDiskRe  = regexp.MustCompile(`^[A-Za-z]:[\\/]?$`)
	serviceRe  = regexp.MustCompile(`^[A-Za-z0-9@._:-]{1,64}$`)
	processRe  = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
	hostNameRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
)

var validLogLevels = map[string]bool{"debug": true, "info": true, "warn": true, "warning": true, "error": true}

// Validate 执行配置合法性校验（spec 5.6.1-2）。
func Validate(cfg *model.Config) error {
	if len(cfg.Hosts) == 0 {
		return &ConfigError{Code: model.CodeConfigRequired, Field: "hosts", Detail: "至少需要一台被巡检主机"}
	}
	if len(cfg.Tasks) == 0 {
		return &ConfigError{Code: model.CodeConfigRequired, Field: "tasks", Detail: "至少需要一个巡检任务"}
	}
	if !validLogLevels[strings.ToLower(cfg.Logging.Level)] {
		return &ConfigError{Code: model.CodeConfigInvalid, Field: "logging.level", Detail: fmt.Sprintf("不支持的日志级别 %q", cfg.Logging.Level)}
	}
	for _, k := range cfg.Items {
		if !k.Valid() {
			return &ConfigError{Code: model.CodeConfigInvalid, Field: "items", Detail: fmt.Sprintf("未知采集项 %q", k)}
		}
	}

	seenHost := map[string]bool{}
	for i, h := range cfg.Hosts {
		field := fmt.Sprintf("hosts[%d]", i)
		if h.Name == "" {
			return &ConfigError{Code: model.CodeConfigRequired, Field: field + ".name", Detail: "主机名称必填"}
		}
		if !hostNameRe.MatchString(h.Name) {
			return &ConfigError{Code: model.CodeConfigInvalid, Field: field + ".name", Detail: fmt.Sprintf("非法主机名称 %q", h.Name)}
		}
		if seenHost[h.Name] {
			return &ConfigError{Code: model.CodeConfigInvalid, Field: field + ".name", Detail: fmt.Sprintf("主机名称重复 %q", h.Name)}
		}
		seenHost[h.Name] = true
		if strings.TrimSpace(h.Address) == "" || strings.ContainsAny(h.Address, " \t\r\n") {
			return &ConfigError{Code: model.CodeConfigRequired, Field: field + ".address", Detail: "地址必填且不能包含空白"}
		}
		if !h.OSFamily.Valid() {
			return &ConfigError{Code: model.CodeConfigInvalid, Field: field + ".os_family", Detail: "仅支持 linux/windows"}
		}
		switch h.Auth.Type {
		case "", "key", "password":
		default:
			return &ConfigError{Code: model.CodeConfigInvalid, Field: field + ".auth.type", Detail: "仅支持 key/password"}
		}
		if h.Auth.Type == "password" && h.Auth.PasswordEnv == "" {
			return &ConfigError{Code: model.CodeConfigRequired, Field: field + ".auth.password_env", Detail: "口令登录必须通过环境变量注入"}
		}
		for _, disk := range h.Disks {
			if !diskRe.MatchString(disk) && !winDiskRe.MatchString(disk) {
				return &ConfigError{Code: model.CodeConfigInvalid, Field: field + ".disks", Detail: fmt.Sprintf("非法挂载点 %q", disk)}
			}
		}
		for _, svc := range h.Services {
			if !serviceRe.MatchString(svc) {
				return &ConfigError{Code: model.CodeConfigInvalid, Field: field + ".services", Detail: fmt.Sprintf("非法服务名 %q", svc)}
			}
		}
		for _, p := range h.Processes {
			if !processRe.MatchString(p) {
				return &ConfigError{Code: model.CodeConfigInvalid, Field: field + ".processes", Detail: fmt.Sprintf("非法进程名 %q", p)}
			}
		}
	}

	seenTask := map[string]bool{}
	for i, t := range cfg.Tasks {
		field := fmt.Sprintf("tasks[%d]", i)
		if t.ID == "" {
			return &ConfigError{Code: model.CodeConfigRequired, Field: field + ".id", Detail: "任务标识必填"}
		}
		if seenTask[t.ID] {
			return &ConfigError{Code: model.CodeConfigInvalid, Field: field + ".id", Detail: fmt.Sprintf("任务标识重复 %q", t.ID)}
		}
		seenTask[t.ID] = true
		if t.Name == "" {
			return &ConfigError{Code: model.CodeConfigRequired, Field: field + ".name", Detail: "任务名称必填"}
		}
		if t.Cron == "" && t.Interval == "" {
			return &ConfigError{Code: model.CodeConfigRequired, Field: field, Detail: "cron 与 interval 至少配置一个"}
		}
		if t.Cron != "" && len(strings.Fields(t.Cron)) != 5 {
			return &ConfigError{Code: model.CodeConfigInvalid, Field: field + ".cron", Detail: "cron 需为 5 段表达式"}
		}
		if t.Interval != "" {
			d, err := time.ParseDuration(t.Interval)
			if err != nil || d <= 0 {
				return &ConfigError{Code: model.CodeConfigInvalid, Field: field + ".interval", Detail: fmt.Sprintf("非法周期 %q", t.Interval)}
			}
		}
		if t.Timezone != "" {
			if _, err := time.LoadLocation(t.Timezone); err != nil {
				return &ConfigError{Code: model.CodeConfigInvalid, Field: field + ".timezone", Detail: fmt.Sprintf("未知时区 %q", t.Timezone)}
			}
		}
		for _, k := range t.Items {
			if !k.Valid() {
				return &ConfigError{Code: model.CodeConfigInvalid, Field: field + ".items", Detail: fmt.Sprintf("未知采集项 %q", k)}
			}
		}
		for _, name := range t.Targets {
			if !seenHost[name] {
				return &ConfigError{Code: model.CodeConfigInvalid, Field: field + ".targets", Detail: fmt.Sprintf("目标主机不存在 %q", name)}
			}
		}
		for key, th := range t.Thresholds {
			if !key.Valid() {
				return &ConfigError{Code: model.CodeConfigInvalid, Field: field + ".thresholds", Detail: fmt.Sprintf("未知采集项 %q", key)}
			}
			if th.For < 0 {
				return &ConfigError{Code: model.CodeConfigInvalid, Field: field + ".thresholds." + string(key), Detail: "for 不能为负"}
			}
			if th.Warning > 0 && th.Critical > 0 && th.Warning > th.Critical {
				return &ConfigError{Code: model.CodeConfigInvalid, Field: field + ".thresholds." + string(key), Detail: "warning 不能大于 critical"}
			}
		}
		if t.FailedAs != "" && t.FailedAs != model.SeverityCritical && t.FailedAs != model.SeverityWarning {
			return &ConfigError{Code: model.CodeConfigInvalid, Field: field + ".failed_as", Detail: "仅支持 critical/warning"}
		}
	}

	if cfg.Notify.Webhook != nil && cfg.Notify.Webhook.URL == "" {
		return &ConfigError{Code: model.CodeConfigRequired, Field: "notify.webhook.url", Detail: "Webhook 地址必填"}
	}
	if cfg.Notify.SMTP != nil {
		if cfg.Notify.SMTP.Host == "" || len(cfg.Notify.SMTP.To) == 0 {
			return &ConfigError{Code: model.CodeConfigRequired, Field: "notify.smtp", Detail: "SMTP host/to 必填"}
		}
	}
	return nil
}

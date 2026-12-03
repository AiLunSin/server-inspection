package config

import (
	"fmt"

	"sip/internal/model"
)

// ConfigError 配置错误，携带定位信息（spec 4.4.5、5.6.3）。
type ConfigError struct {
	Code   string
	File   string
	Line   int
	Field  string
	Detail string
}

func (e *ConfigError) Error() string {
	loc := e.File
	if e.Line > 0 {
		loc = fmt.Sprintf("%s:%d", e.File, e.Line)
	}
	if loc == "" {
		loc = "<config>"
	}
	if e.Field != "" {
		return fmt.Sprintf("%s %s field %s: %s", e.Code, loc, e.Field, e.Detail)
	}
	return fmt.Sprintf("%s %s: %s", e.Code, loc, e.Detail)
}

// Loaded 是加载并校验后的配置与内存索引。
type Loaded struct {
	Config model.Config
	Path   string
	Index  Index
}

// Index 提供按名称/ID 的快速查找。
type Index struct {
	HostByName map[string]model.Host
	TaskByID   map[string]model.Task
}

// TaskItems 返回任务生效采集项（task.items ?? 全局）。
func (l *Loaded) TaskItems(t model.Task) []model.ItemKey {
	return t.EffectiveItems(l.Config.Items)
}

// TargetHosts 返回任务目标主机；targets 为空时返回全部启用主机。
func (l *Loaded) TargetHosts(t model.Task) []model.Host {
	if len(t.Targets) == 0 {
		hosts := make([]model.Host, 0, len(l.Config.Hosts))
		for _, h := range l.Config.Hosts {
			if h.IsEnabled() {
				hosts = append(hosts, h)
			}
		}
		return hosts
	}
	hosts := make([]model.Host, 0, len(t.Targets))
	for _, name := range t.Targets {
		if h, ok := l.Index.HostByName[name]; ok {
			hosts = append(hosts, h)
		}
	}
	return hosts
}

package collector

import (
	"context"
	"sync"
	"time"

	"sip/internal/model"
)

// CollectResult 与通道无关；Sections 是原始 section，解析在 analyze 层完成（取数与判断分离）。
type CollectResult struct {
	Sections map[string]string
	Samples  []model.Sample
	Elapsed  time.Duration
	Err      *model.CollectError
}

// Collector 通道契约；一期 SSH 唯一实现，二期 agent 同接口。
type Collector interface {
	Name() string
	Probe(ctx context.Context, h model.Host) (model.HostInfo, error)
	Collect(ctx context.Context, h model.Host, want []model.ItemKey) (CollectResult, error)
}

// Registry 按名称注册采集通道。
type Registry struct {
	mu sync.RWMutex
	m  map[string]Collector
}

// NewRegistry 创建注册表。
func NewRegistry() *Registry { return &Registry{m: map[string]Collector{}} }

// Register 注册通道。
func (r *Registry) Register(c Collector) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.m[c.Name()] = c
}

// Get 获取通道。
func (r *Registry) Get(name string) (Collector, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	c, ok := r.m[name]
	return c, ok
}

package analyze

import (
	"time"

	"sip/internal/model"
)

// Parsed 是解析输入：原始 section + 生效采集项 + 采集时刻。
type Parsed struct {
	Sections    map[string]string
	Want        []model.ItemKey
	CollectedAt time.Time
	Disks       []string
	Gap         time.Duration
}

// Parser 按 OS 家族解析 section。
type Parser interface {
	OS() model.OSFamily
	Parse(p Parsed) []model.Sample
}

// Registry 按 OS 家族注册解析器。
type Registry struct {
	m map[model.OSFamily]Parser
}

// NewRegistry 创建注册表。
func NewRegistry() *Registry { return &Registry{m: map[model.OSFamily]Parser{}} }

// Register 注册解析器。
func (r *Registry) Register(p Parser) { r.m[p.OS()] = p }

// Get 获取解析器。
func (r *Registry) Get(os model.OSFamily) (Parser, bool) {
	p, ok := r.m[os]
	return p, ok
}

// Wanted 判断采集项是否在 want 中（spec 5.1.5）。
func Wanted(want []model.ItemKey, key model.ItemKey) bool {
	for _, k := range want {
		if k == key {
			return true
		}
	}
	return false
}

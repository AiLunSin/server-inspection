package model

// Threshold 采集项阈值规则（对应技术方案附录 tasks[].thresholds）。
type Threshold struct {
	Warning   float64  `yaml:"warning"`
	Critical  float64  `yaml:"critical"`
	For       int      `yaml:"for"`
	WarningOn []string `yaml:"warning_on"`
}

// Task 巡检任务（spec 6.3）。
type Task struct {
	ID         string                `yaml:"id"`
	Name       string                `yaml:"name"`
	Cron       string                `yaml:"cron"`
	Interval   string                `yaml:"interval"`
	Timezone   string                `yaml:"timezone"`
	Enabled    *bool                 `yaml:"enabled"`
	Items      []ItemKey             `yaml:"items"`
	Targets    []string              `yaml:"targets"`
	Thresholds map[ItemKey]Threshold `yaml:"thresholds"`
	FailedAs   Severity              `yaml:"failed_as"`
}

// IsEnabled 默认启用。
func (t Task) IsEnabled() bool { return t.Enabled == nil || *t.Enabled }

// EffectiveItems 返回任务生效采集项：task.items ?? 全局默认（spec 6.3.4、tasks A4）。
func (t Task) EffectiveItems(global []ItemKey) []ItemKey {
	if len(t.Items) > 0 {
		return append([]ItemKey(nil), t.Items...)
	}
	return append([]ItemKey(nil), global...)
}

// FailedSeverity 采集失败项的默认评级，默认 critical（tasks A2）。
func (t Task) FailedSeverity() Severity {
	if t.FailedAs == SeverityWarning {
		return SeverityWarning
	}
	return SeverityCritical
}

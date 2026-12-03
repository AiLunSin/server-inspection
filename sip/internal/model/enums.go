package model

// OSFamily 被巡检主机操作系统家族。
type OSFamily string

const (
	OSLinux   OSFamily = "linux"
	OSWindows OSFamily = "windows"
)

func (o OSFamily) Valid() bool { return o == OSLinux || o == OSWindows }

// Severity 规则命中级别。
type Severity string

const (
	SeverityWarning  Severity = "warning"
	SeverityCritical Severity = "critical"
)

// Health 总体/主机健康评级。
type Health string

const (
	HealthHealthy  Health = "healthy"
	HealthWarning  Health = "warning"
	HealthCritical Health = "critical"
	HealthUnknown  Health = "unknown"
)

// VerdictStatus 单项判定状态。
type VerdictStatus string

const (
	VerdictOK       VerdictStatus = "ok"
	VerdictWarning  VerdictStatus = "warning"
	VerdictCritical VerdictStatus = "critical"
	VerdictUnknown  VerdictStatus = "unknown"
)

// RunStatus 一次巡检状态。
type RunStatus string

const (
	RunRunning     RunStatus = "running"
	RunFinished    RunStatus = "finished"
	RunInterrupted RunStatus = "interrupted"
	RunMissed      RunStatus = "missed"
)

// Trigger 巡检触发方式。
type Trigger string

const (
	TriggerCron   Trigger = "cron"
	TriggerManual Trigger = "manual"
	TriggerDemo   Trigger = "demo"
)

// AlertStatus 告警四态（pending 为 design §2.8-1 补充，待 spec 回流）。
type AlertStatus string

const (
	AlertPending  AlertStatus = "pending"
	AlertFiring   AlertStatus = "firing"
	AlertAcked    AlertStatus = "acked"
	AlertResolved AlertStatus = "resolved"
)

// SampleStatus 采集状态。
type SampleStatus string

const (
	SampleOK         SampleStatus = "ok"
	SampleFailed     SampleStatus = "failed"
	SampleTimeout    SampleStatus = "timeout"
	SamplePermission SampleStatus = "permission"
	SampleBadData    SampleStatus = "bad_data"
	SampleUnknown    SampleStatus = "unknown"
)

// ParseSeverity 把配置字符串映射为 Severity，缺省返回 warning。
func ParseSeverity(s string) Severity {
	switch Severity(s) {
	case SeverityCritical:
		return SeverityCritical
	default:
		return SeverityWarning
	}
}

// MaxHealth 返回两个健康评级中更严重者。
func MaxHealth(a, b Health) Health {
	rank := func(h Health) int {
		switch h {
		case HealthCritical:
			return 3
		case HealthWarning:
			return 2
		case HealthHealthy:
			return 1
		}
		return 0
	}
	if rank(b) > rank(a) {
		return b
	}
	return a
}

// HealthFromVerdict 把单项判定映射为健康评级。
func HealthFromVerdict(v VerdictStatus) Health {
	switch v {
	case VerdictCritical:
		return HealthCritical
	case VerdictWarning:
		return HealthWarning
	case VerdictOK:
		return HealthHealthy
	}
	return HealthUnknown
}

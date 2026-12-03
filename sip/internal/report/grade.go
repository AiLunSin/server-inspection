package report

import (
	"strings"

	"sip/internal/model"
)

// GradeSamples 计算单台主机健康评级：item → host 取 max，失败项按 failed_as（spec 5.3.1-2）。
func GradeSamples(task model.Task, samples []model.Sample) model.Health {
	health := model.HealthHealthy
	for _, smp := range samples {
		health = model.MaxHealth(health, GradeSample(task, smp))
	}
	return health
}

// SeverityOf 返回单项命中的级别；第二返回值表示是否命中规则。
func SeverityOf(task model.Task, smp model.Sample) (model.Severity, bool) {
	if smp.Status != model.SampleOK {
		return task.FailedSeverity(), true
	}
	th, ok := task.Thresholds[smp.Key]
	if smp.Key == model.ItemServiceState {
		state := stateOf(smp)
		if len(th.WarningOn) > 0 {
			for _, s := range th.WarningOn {
				if state == s {
					return model.SeverityWarning, true
				}
			}
			return "", false
		}
		// 查询失败/未知不是“服务异常”，默认不告警；只有明确异常状态才 warning。
		switch strings.ToLower(state) {
		case "", "active", "running", "accessdenied", "unknown":
			return "", false
		default:
			return model.SeverityWarning, true
		}
	}
	if !ok {
		return "", false
	}
	if th.Critical > 0 && smp.Value >= th.Critical {
		return model.SeverityCritical, true
	}
	if th.Warning > 0 && smp.Value >= th.Warning {
		return model.SeverityWarning, true
	}
	return "", false
}

// GradeSample 计算单项评级。
func GradeSample(task model.Task, smp model.Sample) model.Health {
	sev, hit := SeverityOf(task, smp)
	if !hit {
		return model.HealthHealthy
	}
	return HealthFromSeverity(sev)
}

// HealthFromSeverity 把规则级别映射为健康评级。
func HealthFromSeverity(sev model.Severity) model.Health {
	if sev == model.SeverityCritical {
		return model.HealthCritical
	}
	return model.HealthWarning
}

func stateOf(smp model.Sample) string {
	if smp.Detail == nil {
		return ""
	}
	if v, ok := smp.Detail["state"].(string); ok {
		return v
	}
	return ""
}

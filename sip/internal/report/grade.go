package report

import "sip/internal/model"

// GradeSamples 计算单台主机健康评级：item → host 取 max，失败项按 failed_as（spec 5.3.1-2）。
func GradeSamples(task model.Task, samples []model.Sample) model.Health {
	health := model.HealthHealthy
	for _, smp := range samples {
		health = model.MaxHealth(health, GradeSample(task, smp))
	}
	return health
}

// GradeSample 计算单项评级。
func GradeSample(task model.Task, smp model.Sample) model.Health {
	if smp.Status != model.SampleOK {
		if task.FailedSeverity() == model.SeverityWarning {
			return model.HealthWarning
		}
		return model.HealthCritical
	}
	th, ok := task.Thresholds[smp.Key]
	if !ok {
		return model.HealthHealthy
	}
	if th.Critical > 0 && smp.Value >= th.Critical {
		return model.HealthCritical
	}
	if th.Warning > 0 && smp.Value >= th.Warning {
		return model.HealthWarning
	}
	return model.HealthHealthy
}

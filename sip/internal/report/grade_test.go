package report

import (
	"testing"

	"sip/internal/model"
)

func TestGradeSamples(t *testing.T) {
	task := model.Task{
		FailedAs: model.SeverityCritical,
		Thresholds: map[model.ItemKey]model.Threshold{
			model.ItemCPUUsage: {Warning: 70, Critical: 90},
		},
	}
	cases := []struct {
		name   string
		sample model.Sample
		want   model.Health
	}{
		{"healthy", model.Sample{Key: model.ItemCPUUsage, Value: 40, Status: model.SampleOK}, model.HealthHealthy},
		{"warning", model.Sample{Key: model.ItemCPUUsage, Value: 75, Status: model.SampleOK}, model.HealthWarning},
		{"critical", model.Sample{Key: model.ItemCPUUsage, Value: 95, Status: model.SampleOK}, model.HealthCritical},
		{"failed-critical", model.Sample{Key: model.ItemCPUUsage, Status: model.SampleBadData}, model.HealthCritical},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := GradeSamples(task, []model.Sample{tc.sample}); got != tc.want {
				t.Fatalf("got %s want %s", got, tc.want)
			}
		})
	}
}

func TestFailedAsWarning(t *testing.T) {
	task := model.Task{FailedAs: model.SeverityWarning}
	got := GradeSamples(task, []model.Sample{{Key: model.ItemCPUUsage, Status: model.SampleBadData}})
	if got != model.HealthWarning {
		t.Fatalf("got %s want warning", got)
	}
}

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
func TestServiceStateWarningOn(t *testing.T) {
	task := model.Task{Thresholds: map[model.ItemKey]model.Threshold{
		model.ItemServiceState: {WarningOn: []string{"inactive", "failed"}},
	}}
	inactive := model.Sample{
		Key: model.ItemServiceState, Instance: "nginx", Status: model.SampleOK, Value: 0,
		Detail: map[string]any{"state": "inactive"},
	}
	active := model.Sample{
		Key: model.ItemServiceState, Instance: "nginx", Status: model.SampleOK, Value: 1,
		Detail: map[string]any{"state": "active"},
	}
	if sev, hit := SeverityOf(task, inactive); !hit || sev != model.SeverityWarning {
		t.Fatalf("inactive should be warning, got %v hit=%v", sev, hit)
	}
	if _, hit := SeverityOf(task, active); hit {
		t.Fatal("active should not hit")
	}
}

func TestServiceStateDefaultRule(t *testing.T) {
	task := model.Task{}
	stopped := model.Sample{
		Key: model.ItemServiceState, Status: model.SampleOK,
		Detail: map[string]any{"state": "Stopped"},
	}
	if sev, hit := SeverityOf(task, stopped); !hit || sev != model.SeverityWarning {
		t.Fatalf("stopped without warning_on should warn, got %v hit=%v", sev, hit)
	}
}

func TestServiceStateQueryFailureNoDefaultWarning(t *testing.T) {
	task := model.Task{}
	for _, state := range []string{"AccessDenied", "Unknown"} {
		smp := model.Sample{
			Key: model.ItemServiceState, Status: model.SampleOK,
			Detail: map[string]any{"state": state},
		}
		if sev, hit := SeverityOf(task, smp); hit {
			t.Fatalf("state %s should not hit by default, got %v", state, sev)
		}
	}
}

func TestSeverityNumericBoundaries(t *testing.T) {
	task := model.Task{Thresholds: map[model.ItemKey]model.Threshold{
		model.ItemCPUUsage: {Warning: 70, Critical: 90},
	}}
	cases := []struct {
		v   float64
		sev model.Severity
		hit bool
	}{
		{69.9, "", false},
		{70, model.SeverityWarning, true},
		{89.9, model.SeverityWarning, true},
		{90, model.SeverityCritical, true},
	}
	for _, c := range cases {
		sev, hit := SeverityOf(task, model.Sample{Key: model.ItemCPUUsage, Value: c.v, Status: model.SampleOK})
		if sev != c.sev || hit != c.hit {
			t.Fatalf("value %v: got (%s,%v), want (%s,%v)", c.v, sev, hit, c.sev, c.hit)
		}
	}
}

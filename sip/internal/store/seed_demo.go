package store

import (
	"context"

	"time"

	"sip/internal/model"
)

// SeedDemo 写入确定性的演示数据（trigger=demo），供 --demo 离线体验（tasks A8 / T15）。
func (s *Store) SeedDemo(ctx context.Context) error {
	now := time.Now().UTC().Truncate(time.Second)

	hosts := []model.Host{
		{
			Name: "web-01", Address: "10.0.0.11", Port: 22, OSFamily: model.OSLinux,
			Auth:  model.HostAuth{Type: "key", User: "sip", KeyPath: "~/.ssh/id_ed25519"},
			Disks: []string{"/"}, Services: []string{"nginx"}, Processes: []string{"nginx"},
		},
		{
			Name: "win-db-01", Address: "10.0.0.21", Port: 22, OSFamily: model.OSWindows,
			Auth:  model.HostAuth{Type: "password", User: "sip", PasswordEnv: "WIN_DB01_PASS"},
			Disks: []string{"C:"}, Services: []string{"MSSQLSERVER"},
		},
	}
	if err := s.UpsertHosts(ctx, hosts); err != nil {
		return err
	}

	tasks := []model.Task{
		{
			ID: "daily-core", Name: "核心主机每日巡检", Cron: "0 2 * * *", Timezone: "Asia/Shanghai",
			Items:   []model.ItemKey{model.ItemCPUUsage, model.ItemMemUsage, model.ItemDiskUsage},
			Targets: []string{"web-01", "win-db-01"},
			Thresholds: map[model.ItemKey]model.Threshold{
				model.ItemCPUUsage:  {Warning: 70, Critical: 90, For: 3},
				model.ItemMemUsage:  {Warning: 80, Critical: 92, For: 3},
				model.ItemDiskUsage: {Warning: 80, Critical: 90, For: 1},
			},
			FailedAs: model.SeverityCritical,
		},
	}
	if err := s.UpsertTasks(ctx, tasks, nil); err != nil {
		return err
	}

	type demoRun struct {
		id      string
		planned time.Time
		overall model.Health
		web     map[model.ItemKey]float64
		db      map[model.ItemKey]float64
	}
	runs := []demoRun{
		{
			id: "rpt_demo_healthy", planned: now.Add(-2 * time.Hour), overall: model.HealthHealthy,
			web: map[model.ItemKey]float64{model.ItemCPUUsage: 35, model.ItemMemUsage: 52, model.ItemDiskUsage: 61},
			db:  map[model.ItemKey]float64{model.ItemCPUUsage: 22, model.ItemMemUsage: 44, model.ItemDiskUsage: 58},
		},
		{
			id: "rpt_demo_warning", planned: now.Add(-1 * time.Hour), overall: model.HealthWarning,
			web: map[model.ItemKey]float64{model.ItemCPUUsage: 76, model.ItemMemUsage: 83, model.ItemDiskUsage: 63},
			db:  map[model.ItemKey]float64{model.ItemCPUUsage: 31, model.ItemMemUsage: 47, model.ItemDiskUsage: 60},
		},
		{
			id: "rpt_demo_critical", planned: now, overall: model.HealthCritical,
			web: map[model.ItemKey]float64{model.ItemCPUUsage: 41, model.ItemMemUsage: 55, model.ItemDiskUsage: 66},
			db:  map[model.ItemKey]float64{model.ItemCPUUsage: 94, model.ItemMemUsage: 88, model.ItemDiskUsage: 92},
		},
	}

	for _, dr := range runs {
		run := model.Run{
			ID: dr.id, TaskID: "daily-core", Trigger: model.TriggerDemo, PlannedAt: dr.planned,
			StartedAt: dr.planned, Status: model.RunFinished, Overall: dr.overall,
			HostTotal: 2, HostOK: 2,
		}
		finished := dr.planned.Add(2 * time.Second)
		run.FinishedAt = &finished
		if err := s.CreateRun(ctx, run); err != nil {
			return err
		}
		for _, hv := range []struct {
			host    string
			vals    map[model.ItemKey]float64
			diskIns string
		}{
			{host: "web-01", vals: dr.web, diskIns: "/"},
			{host: "win-db-01", vals: dr.db, diskIns: "C:"},
		} {
			if err := s.UpsertHostRun(ctx, model.HostRun{RunID: run.ID, HostID: hv.host, Status: "ok", Health: dr.overall, DurationMS: 120}); err != nil {
				return err
			}
			var samples []model.Sample
			for key, value := range hv.vals {
				instance := ""
				if key == model.ItemDiskUsage {
					instance = hv.diskIns
				}
				samples = append(samples, model.Sample{
					Key: key, Instance: instance, Value: value, Unit: key.Unit(),
					Status: model.SampleOK, CollectedAt: dr.planned,
				})
			}
			if err := s.BatchInsertSamples(ctx, run.ID, hv.host, samples); err != nil {
				return err
			}
		}
	}

	alerts := []model.Alert{
		{
			ID: "alt_demo_firing", Fingerprint: "demo-cpu-web-01", RunID: "rpt_demo_critical",
			HostID: "web-01", ItemKey: model.ItemCPUUsage, RuleID: "cpu.usage",
			Level: model.SeverityWarning, Status: model.AlertFiring, SampleStatus: "ok", Value: 76,
			Threshold: "warning>=70", FirstAt: now.Add(-90 * time.Minute), LastAt: now.Add(-5 * time.Minute),
		},
		{
			ID: "alt_demo_pending", Fingerprint: "demo-mem-win-db-01", RunID: "rpt_demo_critical",
			HostID: "win-db-01", ItemKey: model.ItemMemUsage, RuleID: "mem.usage",
			Level: model.SeverityWarning, Status: model.AlertPending, SampleStatus: "ok", Value: 88,
			Threshold: "warning>=80", FirstAt: now.Add(-10 * time.Minute), LastAt: now,
		},
		{
			ID: "alt_demo_resolved", Fingerprint: "demo-disk-web-01", RunID: "rpt_demo_warning",
			HostID: "web-01", ItemKey: model.ItemDiskUsage, Instance: "/", RuleID: "disk.usage",
			Level: model.SeverityWarning, Status: model.AlertResolved, SampleStatus: "ok", Value: 63,
			Threshold: "warning>=80", FirstAt: now.Add(-3 * time.Hour), LastAt: now.Add(-2 * time.Hour),
		},
	}
	for _, a := range alerts {
		if a.Status == model.AlertResolved {
			t := now.Add(-2 * time.Hour)
			a.ResolvedAt = &t
		}
		if err := s.UpsertAlert(ctx, a); err != nil {
			return err
		}
	}

	return nil
}

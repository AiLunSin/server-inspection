package web

import (
	"testing"
	"time"

	"sip/internal/model"
)

func TestBuildTrendsNormalizes(t *testing.T) {
	base := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	metrics := []model.MetricHourly{
		{HostID: "h1", ItemKey: model.ItemCPUUsage, HourTS: base, Avg: 10},
		{HostID: "h1", ItemKey: model.ItemCPUUsage, HourTS: base.Add(time.Hour), Avg: 20},
		{HostID: "h1", ItemKey: model.ItemDiskUsage, Instance: "/", HourTS: base, Avg: 50},
	}
	out := buildTrends(metrics)
	if len(out) != 2 {
		t.Fatalf("series = %#v", out)
	}
	if out[0].Key != model.ItemCPUUsage && out[1].Key != model.ItemCPUUsage {
		t.Fatalf("cpu series missing: %#v", out)
	}
	for _, s := range out {
		if s.Key == model.ItemCPUUsage {
			if len(s.Points) != 2 || s.Points[0].Height != 50 || s.Points[1].Height != 100 {
				t.Fatalf("cpu trend = %#v", s)
			}
			if s.Latest != 20 {
				t.Fatalf("latest = %v", s.Latest)
			}
		}
	}
}

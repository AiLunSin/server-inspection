package report

import (
	"strings"
	"testing"
	"time"

	"sip/internal/model"
)

func testView() *model.RunView {
	return &model.RunView{
		Run: model.Run{
			ID: "rpt_test", TaskID: "t1", Trigger: model.TriggerManual,
			PlannedAt: time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC),
			Overall:   model.HealthWarning, HostTotal: 1, HostOK: 1,
		},
		HostRuns: []model.HostRun{{RunID: "rpt_test", HostID: "h1", Status: "ok", Health: model.HealthWarning}},
		Samples: []model.Sample{
			{HostID: "h1", Key: model.ItemCPUUsage, Value: 75, Unit: "percent", Status: model.SampleOK},
			{HostID: "h1", Key: model.ItemDiskUsage, Instance: "/", Value: 60, Unit: "percent", Status: model.SampleOK},
		},
	}
}

func TestMarkdownExport(t *testing.T) {
	md := Markdown(testView())
	for _, want := range []string{"# 巡检报告 rpt_test", "| h1 | ok | warning |", "cpu.usage", "disk.usage", "/"} {
		if !strings.Contains(md, want) {
			t.Fatalf("markdown missing %q:\n%s", want, md)
		}
	}
}

func TestHTMLExportEscapes(t *testing.T) {
	v := testView()
	v.HostRuns[0].HostID = `<script>alert(1)</script>`
	out := HTML(v)
	if strings.Contains(out, "<script>alert(1)</script>") {
		t.Fatal("host id not escaped")
	}
	if !strings.Contains(out, "&lt;script&gt;") {
		t.Fatalf("expected escaped value:\n%s", out)
	}
	if !strings.Contains(out, "巡检报告 rpt_test") {
		t.Fatal("title missing")
	}
}

package windows

import (
	"testing"
	"time"

	"sip/internal/analyze"
	"sip/internal/model"
)

const payload = `{
  "os": {"caption": "Microsoft Windows Server 2022", "version": "10.0.20348"},
  "cpu": {"percent_processor_time": 37.5},
  "mem": {"total_kb": 1000, "free_kb": 400},
  "disk": [
    {"device_id": "C:", "size": 1000, "free_space": 200}
  ],
  "svc": {"MSSQLSERVER": "Stopped", "W3SVC": "Running"},
  "proc_count": 42,
  "collected": ["os", "cpu", "mem", "disk", "svc", "proc_count"]
}`

func TestParseAll(t *testing.T) {
	in := analyze.Parsed{
		Sections: map[string]string{"win.json": payload},
		Want: []model.ItemKey{
			model.ItemSysInfo, model.ItemCPUUsage, model.ItemMemUsage,
			model.ItemDiskUsage, model.ItemServiceState, model.ItemProcCount,
		},
		CollectedAt: time.Now(),
	}
	got := NewParser().Parse(in)
	byKey := map[model.ItemKey][]model.Sample{}
	for _, s := range got {
		byKey[s.Key] = append(byKey[s.Key], s)
	}
	if len(byKey[model.ItemCPUUsage]) != 1 || byKey[model.ItemCPUUsage][0].Value != 37.5 {
		t.Fatalf("cpu = %#v", byKey[model.ItemCPUUsage])
	}
	mem := byKey[model.ItemMemUsage]
	if len(mem) != 1 || mem[0].Value != 60 {
		t.Fatalf("mem = %#v", mem)
	}
	disk := byKey[model.ItemDiskUsage]
	if len(disk) != 1 || disk[0].Instance != "C:" || disk[0].Value != 80 {
		t.Fatalf("disk = %#v", disk)
	}
	svc := byKey[model.ItemServiceState]
	if len(svc) != 2 {
		t.Fatalf("svc = %#v", svc)
	}
	states := map[string]string{}
	for _, s := range svc {
		states[s.Instance] = s.Detail["state"].(string)
	}
	if states["MSSQLSERVER"] != "Stopped" || states["W3SVC"] != "Running" {
		t.Fatalf("states = %#v", states)
	}
	if proc := byKey[model.ItemProcCount]; len(proc) != 1 || proc[0].Value != 42 {
		t.Fatalf("proccount = %#v", proc)
	}
	if info := byKey[model.ItemSysInfo]; len(info) != 1 || info[0].Detail["caption"] == "" {
		t.Fatalf("sysinfo = %#v", info)
	}
}

func TestWantFilter(t *testing.T) {
	in := analyze.Parsed{
		Sections:    map[string]string{"win.json": payload},
		Want:        []model.ItemKey{model.ItemMemUsage},
		CollectedAt: time.Now(),
	}
	got := NewParser().Parse(in)
	if len(got) != 1 || got[0].Key != model.ItemMemUsage {
		t.Fatalf("want filter failed: %#v", got)
	}
}

func TestMissingPayloadIsBadData(t *testing.T) {
	in := analyze.Parsed{
		Sections:    map[string]string{},
		Want:        []model.ItemKey{model.ItemCPUUsage},
		CollectedAt: time.Now(),
	}
	got := NewParser().Parse(in)
	if len(got) != 1 || got[0].Status != model.SampleBadData {
		t.Fatalf("want bad_data, got %#v", got)
	}
}

func TestUnsupportedItemIsBadData(t *testing.T) {
	in := analyze.Parsed{
		Sections:    map[string]string{"win.json": payload},
		Want:        []model.ItemKey{model.ItemDiskIO},
		CollectedAt: time.Now(),
	}
	got := NewParser().Parse(in)
	if len(got) != 1 || got[0].Status != model.SampleBadData {
		t.Fatalf("want bad_data, got %#v", got)
	}
}

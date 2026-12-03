package linux

import (
	"math"
	"testing"
	"time"

	"sip/internal/analyze"
	"sip/internal/model"
)

func TestParseCPU(t *testing.T) {
	in := analyze.Parsed{
		Sections: map[string]string{
			"proc.stat.1": "cpu  100 0 100 800 0 0 0 0 0 0",
			"proc.stat.2": "cpu  150 0 150 900 0 0 0 0 0 0",
			"clock":       "100",
		},
		Want:        []model.ItemKey{model.ItemCPUUsage},
		CollectedAt: time.Now(),
	}
	got := NewParser().Parse(in)
	if len(got) != 1 {
		t.Fatalf("samples = %d", len(got))
	}
	if got[0].Status != model.SampleOK {
		t.Fatalf("status = %s", got[0].Status)
	}
	if math.Abs(got[0].Value-50) > 0.01 {
		t.Fatalf("cpu usage = %v, want 50", got[0].Value)
	}
}

func TestParseCPUBadData(t *testing.T) {
	in := analyze.Parsed{
		Sections:    map[string]string{"proc.stat.1": "cpu  1 0 1 1"},
		Want:        []model.ItemKey{model.ItemCPUUsage},
		CollectedAt: time.Now(),
	}
	got := NewParser().Parse(in)
	if len(got) != 1 || got[0].Status != model.SampleBadData {
		t.Fatalf("want bad_data, got %#v", got)
	}
}

func TestParseMem(t *testing.T) {
	in := analyze.Parsed{
		Sections: map[string]string{
			"proc.meminfo": "MemTotal:       1000 kB\nMemAvailable:    400 kB\nMemFree: 100 kB\nBuffers: 50 kB\nCached: 50 kB\n",
		},
		Want:        []model.ItemKey{model.ItemMemUsage},
		CollectedAt: time.Now(),
	}
	got := NewParser().Parse(in)
	if len(got) != 1 || got[0].Status != model.SampleOK {
		t.Fatalf("bad result: %#v", got)
	}
	if math.Abs(got[0].Value-60) > 0.01 {
		t.Fatalf("mem usage = %v, want 60", got[0].Value)
	}
}

func TestWantFilter(t *testing.T) {
	in := analyze.Parsed{
		Sections: map[string]string{
			"proc.stat.1":  "cpu  100 0 100 800 0 0 0 0 0 0",
			"proc.stat.2":  "cpu  150 0 150 900 0 0 0 0 0 0",
			"clock":        "100",
			"proc.meminfo": "MemTotal: 1000 kB\nMemAvailable: 500 kB\n",
		},
		Want:        []model.ItemKey{model.ItemMemUsage},
		CollectedAt: time.Now(),
	}
	got := NewParser().Parse(in)
	if len(got) != 1 || got[0].Key != model.ItemMemUsage {
		t.Fatalf("want only mem sample, got %#v", got)
	}
}

package protocol

import "testing"

func TestParseWinJSON(t *testing.T) {
	raw := []byte(`{
      "os": {"caption": "Windows Server 2022", "version": "10.0"},
      "cpu": {"percent_processor_time": 12.5},
      "mem": {"total_kb": 2048, "free_kb": 1024},
      "disk": [{"device_id": "C:", "size": 100, "free_space": 25}],
      "svc": {"W3SVC": "Running"},
      "proc_count": 9,
      "collected": ["os", "cpu", "mem", "disk", "svc", "proc_count"]
    }`)
	p, err := ParseWinJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if p.OS.Caption != "Windows Server 2022" || p.CPU.PercentProcessorTime != 12.5 {
		t.Fatalf("payload = %#v", p)
	}
	if p.Mem.TotalKB != 2048 || p.Disk[0].DeviceID != "C:" || p.Svc["W3SVC"] != "Running" {
		t.Fatalf("payload = %#v", p)
	}
	if p.ProcCount != 9 || len(p.Collected) != 6 {
		t.Fatalf("payload = %#v", p)
	}
}

func TestParseWinJSONInvalid(t *testing.T) {
	if _, err := ParseWinJSON([]byte("not json")); err == nil {
		t.Fatal("expected error")
	}
}

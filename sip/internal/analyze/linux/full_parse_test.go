package linux

import (
	"math"
	"strings"
	"testing"
	"time"

	"sip/internal/analyze"
	"sip/internal/model"
)

const (
	dfUsage = `Filesystem     1024-blocks      Used Available Capacity Mounted on
/dev/sda1          100000     40000     60000      40% /
tmpfs                1000         0      1000       0% /run
`
	dfInode = `Filesystem       Inodes  IUsed   IFree IUse% Mounted on
/dev/sda1         50000  20000   30000   40% /
`
	diskstats1 = `8       0 sda 100 0 1000 0 50 0 500 0 0 0 0
7       0 loop0 0 0 999 0 0 0 999 0 0 0 0
`
	diskstats2 = `8       0 sda 200 0 3000 0 100 0 1500 0 0 0 0
7       0 loop0 0 0 999 0 0 0 999 0 0 0 0
`
)

func findSample(samples []model.Sample, key model.ItemKey, instance string) *model.Sample {
	for i := range samples {
		if samples[i].Key == key && samples[i].Instance == instance {
			return &samples[i]
		}
	}
	return nil
}

func fullParsed() analyze.Parsed {
	return analyze.Parsed{
		Sections: map[string]string{
			"df.usage":         dfUsage,
			"df.inode":         dfInode,
			"proc.diskstats.1": diskstats1,
			"proc.diskstats.2": diskstats2,
			"proc.loadavg":     "0.52 0.40 0.30 1/100 1234\n",
			"proc.count":       "42\n",
			"proc:nginx":       "3\n",
			"unit:nginx":       "active\n",
			"sys.uname":        "Linux 5.15.0 x86_64\n",
		},
		Want: []model.ItemKey{
			model.ItemSysInfo, model.ItemCPULoad, model.ItemMemUsage, model.ItemSwapUsage,
			model.ItemDiskUsage, model.ItemDiskInode, model.ItemDiskIO,
			model.ItemProcCount, model.ItemProcState, model.ItemServiceState,
		},
		CollectedAt: time.Now(),
		Disks:       []string{"/"},
		Gap:         500 * time.Millisecond,
	}
}

func TestParseFullDisk(t *testing.T) {
	got := NewParser().Parse(fullParsed())

	usage := findSample(got, model.ItemDiskUsage, "/")
	if usage == nil || usage.Status != model.SampleOK || math.Abs(usage.Value-40) > 0.01 {
		t.Fatalf("disk.usage = %#v", usage)
	}
	if findSample(got, model.ItemDiskUsage, "/run") != nil {
		t.Fatal("disks 过滤未生效：不应包含 /run")
	}

	inode := findSample(got, model.ItemDiskInode, "/")
	if inode == nil || math.Abs(inode.Value-40) > 0.01 {
		t.Fatalf("disk.inode = %#v", inode)
	}

	io := findSample(got, model.ItemDiskIO, "sda")
	if io == nil || io.Status != model.SampleOK {
		t.Fatalf("disk.io = %#v", io)
	}
	want := float64((2000+1000)*512) / 0.5
	if math.Abs(io.Value-want) > 1 {
		t.Fatalf("disk.io = %v, want %v", io.Value, want)
	}
	if findSample(got, model.ItemDiskIO, "loop0") != nil {
		t.Fatal("loop 设备应被跳过")
	}
}

func TestParseFullMisc(t *testing.T) {
	got := NewParser().Parse(fullParsed())

	load := findSample(got, model.ItemCPULoad, "")
	if load == nil || math.Abs(load.Value-0.52) > 0.001 {
		t.Fatalf("cpu.load = %#v", load)
	}

	count := findSample(got, model.ItemProcCount, "")
	if count == nil || count.Value != 42 {
		t.Fatalf("proc.count = %#v", count)
	}

	proc := findSample(got, model.ItemProcState, "nginx")
	if proc == nil || proc.Value != 3 {
		t.Fatalf("proc.state = %#v", proc)
	}

	svc := findSample(got, model.ItemServiceState, "nginx")
	if svc == nil || svc.Value != 1 || svc.Detail["state"] != "active" {
		t.Fatalf("service.state = %#v", svc)
	}

	sys := findSample(got, model.ItemSysInfo, "")
	if sys == nil || !strings.Contains(sys.Detail["uname"].(string), "Linux") {
		t.Fatalf("sys.info = %#v", sys)
	}
}

func TestDiskFilterEmptyIncludesAll(t *testing.T) {
	in := fullParsed()
	in.Disks = nil
	got := NewParser().Parse(in)
	if findSample(got, model.ItemDiskUsage, "/run") == nil {
		t.Fatal("未配置 disks 时应包含全部挂载点")
	}
}

func TestMissingSectionsAreBadData(t *testing.T) {
	in := analyze.Parsed{
		Sections:    map[string]string{},
		Want:        []model.ItemKey{model.ItemDiskIO, model.ItemDiskUsage, model.ItemServiceState, model.ItemProcState},
		CollectedAt: time.Now(),
	}
	got := NewParser().Parse(in)
	if len(got) != 4 {
		t.Fatalf("samples = %d", len(got))
	}
	for _, s := range got {
		if s.Status != model.SampleBadData {
			t.Fatalf("%s 应为 bad_data, got %s", s.Key, s.Status)
		}
	}
}

func TestProcStateBadNumber(t *testing.T) {
	in := analyze.Parsed{
		Sections:    map[string]string{"proc:nginx": "abc"},
		Want:        []model.ItemKey{model.ItemProcState},
		CollectedAt: time.Now(),
	}
	got := NewParser().Parse(in)
	if len(got) != 1 || got[0].Status != model.SampleBadData {
		t.Fatalf("want bad_data, got %#v", got)
	}
}

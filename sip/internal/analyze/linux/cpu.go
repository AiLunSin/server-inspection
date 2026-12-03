package linux

import (
	"strconv"
	"strings"

	"sip/internal/analyze"
	"sip/internal/model"
)

type cpuTimes struct {
	total uint64
	idle  uint64
}

func parseCPU(in analyze.Parsed) []model.Sample {
	s1, ok1 := in.Sections["proc.stat.1"]
	s2, ok2 := in.Sections["proc.stat.2"]
	if !ok1 || !ok2 {
		return []model.Sample{badSample(model.ItemCPUUsage, "", in.CollectedAt, "missing /proc/stat samples")}
	}
	t1, err := parseCPUTimes(s1)
	if err != nil {
		return []model.Sample{badSample(model.ItemCPUUsage, "", in.CollectedAt, err.Error())}
	}
	t2, err := parseCPUTimes(s2)
	if err != nil {
		return []model.Sample{badSample(model.ItemCPUUsage, "", in.CollectedAt, err.Error())}
	}
	if t2.total <= t1.total {
		return []model.Sample{badSample(model.ItemCPUUsage, "", in.CollectedAt, "cpu jiffies did not advance")}
	}
	dt := t2.total - t1.total
	di := uint64(0)
	if t2.idle >= t1.idle {
		di = t2.idle - t1.idle
	}
	usage := float64(dt-di) / float64(dt) * 100
	if usage < 0 {
		usage = 0
	}
	if usage > 100 {
		usage = 100
	}
	hz := parseHZ(in.Sections["clock"])
	return []model.Sample{okSample(model.ItemCPUUsage, "", usage, "percent", in.CollectedAt, map[string]any{
		"hz":          hz,
		"delta_total": dt,
		"delta_idle":  di,
	})}
}

func parseCPUTimes(data string) (cpuTimes, error) {
	for _, line := range strings.Split(data, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 || fields[0] != "cpu" {
			continue
		}
		var vals []uint64
		for _, f := range fields[1:] {
			v, err := strconv.ParseUint(f, 10, 64)
			if err != nil {
				return cpuTimes{}, err
			}
			vals = append(vals, v)
		}
		var total uint64
		for _, v := range vals {
			total += v
		}
		var idle uint64
		if len(vals) > 3 {
			idle += vals[3]
		}
		if len(vals) > 4 {
			idle += vals[4]
		}
		return cpuTimes{total: total, idle: idle}, nil
	}
	return cpuTimes{}, errMissingField("proc.stat cpu")
}

func parseHZ(data string) uint64 {
	fields := strings.Fields(strings.TrimSpace(data))
	if len(fields) == 0 {
		return 100
	}
	v, err := strconv.ParseUint(fields[0], 10, 64)
	if err != nil || v == 0 {
		return 100
	}
	return v
}

type fieldError string

func (e fieldError) Error() string { return "missing field: " + string(e) }

func errMissingField(name string) error { return fieldError(name) }

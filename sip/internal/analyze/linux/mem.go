package linux

import (
	"strconv"
	"strings"

	"sip/internal/analyze"
	"sip/internal/model"
)

func parseMem(in analyze.Parsed) []model.Sample {
	data, ok := in.Sections["proc.meminfo"]
	if !ok {
		return []model.Sample{badSample(model.ItemMemUsage, "", in.CollectedAt, "missing /proc/meminfo")}
	}
	kv, err := parseMeminfo(data)
	if err != nil {
		return []model.Sample{badSample(model.ItemMemUsage, "", in.CollectedAt, err.Error())}
	}
	total := kv["MemTotal"]
	if total == 0 {
		return []model.Sample{badSample(model.ItemMemUsage, "", in.CollectedAt, "MemTotal is zero")}
	}
	available, ok := kv["MemAvailable"]
	if !ok {
		available = kv["MemFree"] + kv["Buffers"] + kv["Cached"]
	}
	if available > total {
		available = total
	}
	used := total - available
	usage := float64(used) / float64(total) * 100
	return []model.Sample{okSample(model.ItemMemUsage, "", usage, "percent", in.CollectedAt, map[string]any{
		"total_kb":     total,
		"available_kb": available,
	})}
}

func parseSwap(in analyze.Parsed) []model.Sample {
	data, ok := in.Sections["proc.meminfo"]
	if !ok {
		return []model.Sample{badSample(model.ItemSwapUsage, "", in.CollectedAt, "missing /proc/meminfo")}
	}
	kv, err := parseMeminfo(data)
	if err != nil {
		return []model.Sample{badSample(model.ItemSwapUsage, "", in.CollectedAt, err.Error())}
	}
	total := kv["SwapTotal"]
	if total == 0 {
		return []model.Sample{okSample(model.ItemSwapUsage, "", 0, "percent", in.CollectedAt, map[string]any{"total_kb": uint64(0)})}
	}
	free := kv["SwapFree"]
	if free > total {
		free = total
	}
	usage := float64(total-free) / float64(total) * 100
	return []model.Sample{okSample(model.ItemSwapUsage, "", usage, "percent", in.CollectedAt, map[string]any{
		"total_kb": total,
		"free_kb":  free,
	})}
}

func parseMeminfo(data string) (map[string]uint64, error) {
	out := map[string]uint64{}
	for _, line := range strings.Split(data, "\n") {
		parts := strings.Fields(line)
		if len(parts) < 2 {
			continue
		}
		key := strings.TrimSuffix(parts[0], ":")
		v, err := strconv.ParseUint(parts[1], 10, 64)
		if err != nil {
			continue
		}
		out[key] = v
	}
	if len(out) == 0 {
		return nil, errMissingField("MemTotal")
	}
	return out, nil
}

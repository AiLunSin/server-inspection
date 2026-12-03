package linux

import (
	"strconv"
	"strings"

	"sip/internal/analyze"
	"sip/internal/model"
)

func parseLoad(in analyze.Parsed) []model.Sample {
	data, ok := in.Sections["proc.loadavg"]
	if !ok || strings.TrimSpace(data) == "" {
		return []model.Sample{badSample(model.ItemCPULoad, "", in.CollectedAt, "missing /proc/loadavg")}
	}
	fields := strings.Fields(data)
	if len(fields) < 3 {
		return []model.Sample{badSample(model.ItemCPULoad, "", in.CollectedAt, "loadavg has fewer than 3 fields")}
	}
	vals := make([]float64, 0, 3)
	for _, f := range fields[:3] {
		v, err := strconv.ParseFloat(f, 64)
		if err != nil {
			return []model.Sample{badSample(model.ItemCPULoad, "", in.CollectedAt, "invalid loadavg value: "+f)}
		}
		vals = append(vals, v)
	}
	return []model.Sample{okSample(model.ItemCPULoad, "", vals[0], "load", in.CollectedAt, map[string]any{
		"1m":  vals[0],
		"5m":  vals[1],
		"15m": vals[2],
	})}
}

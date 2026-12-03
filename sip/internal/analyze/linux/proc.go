package linux

import (
	"sort"
	"strconv"
	"strings"

	"sip/internal/analyze"
	"sip/internal/model"
)

func parseProcCount(in analyze.Parsed) []model.Sample {
	data, ok := in.Sections["proc.count"]
	if !ok || strings.TrimSpace(data) == "" {
		return []model.Sample{badSample(model.ItemProcCount, "", in.CollectedAt, "missing process count")}
	}
	n, err := strconv.Atoi(strings.TrimSpace(data))
	if err != nil || n < 0 {
		return []model.Sample{badSample(model.ItemProcCount, "", in.CollectedAt, "invalid process count: "+data)}
	}
	return []model.Sample{okSample(model.ItemProcCount, "", float64(n), "count", in.CollectedAt, nil)}
}

func parseProcState(in analyze.Parsed) []model.Sample {
	var names []string
	for section := range in.Sections {
		if strings.HasPrefix(section, "proc:") {
			names = append(names, strings.TrimPrefix(section, "proc:"))
		}
	}
	if len(names) == 0 {
		return []model.Sample{badSample(model.ItemProcState, "", in.CollectedAt, "no process sections")}
	}
	sort.Strings(names)
	out := make([]model.Sample, 0, len(names))
	for _, name := range names {
		raw := strings.TrimSpace(in.Sections["proc:"+name])
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			out = append(out, badSample(model.ItemProcState, name, in.CollectedAt, "invalid process count: "+raw))
			continue
		}
		out = append(out, okSample(model.ItemProcState, name, float64(n), "count", in.CollectedAt, nil))
	}
	return out
}

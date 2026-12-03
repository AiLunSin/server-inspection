package linux

import (
	"sort"
	"strings"

	"sip/internal/analyze"
	"sip/internal/model"
)

func parseServiceState(in analyze.Parsed) []model.Sample {
	var names []string
	for section := range in.Sections {
		if strings.HasPrefix(section, "unit:") {
			names = append(names, strings.TrimPrefix(section, "unit:"))
		}
	}
	if len(names) == 0 {
		return []model.Sample{badSample(model.ItemServiceState, "", in.CollectedAt, "no service sections")}
	}
	sort.Strings(names)
	out := make([]model.Sample, 0, len(names))
	for _, name := range names {
		state := strings.TrimSpace(in.Sections["unit:"+name])
		if state == "" {
			state = "unknown"
		}
		value := 0.0
		if state == "active" {
			value = 1
		}
		out = append(out, okSample(model.ItemServiceState, name, value, "", in.CollectedAt, map[string]any{
			"state": state,
		}))
	}
	return out
}

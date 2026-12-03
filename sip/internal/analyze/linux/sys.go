package linux

import (
	"strings"

	"sip/internal/analyze"
	"sip/internal/model"
)

func parseSysInfo(in analyze.Parsed) []model.Sample {
	data, ok := in.Sections["sys.uname"]
	if !ok || strings.TrimSpace(data) == "" {
		return []model.Sample{badSample(model.ItemSysInfo, "", in.CollectedAt, "missing uname output")}
	}
	return []model.Sample{okSample(model.ItemSysInfo, "", 0, "", in.CollectedAt, map[string]any{
		"uname": strings.TrimSpace(data),
	})}
}

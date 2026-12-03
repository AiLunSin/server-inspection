package windows

import (
	"sort"
	"strings"
	"time"

	"sip/internal/analyze"
	"sip/internal/collector/protocol"
	"sip/internal/model"
)

// Parser Windows 解析器：吃 JSON，不吃本地化文本。
type Parser struct{}

// NewParser 创建 Windows 解析器。
func NewParser() *Parser { return &Parser{} }

// OS 返回 windows。
func (*Parser) OS() model.OSFamily { return model.OSWindows }

// Parse 按 want 把 Windows JSON 映射为 Sample。
func (*Parser) Parse(in analyze.Parsed) []model.Sample {
	raw := strings.TrimSpace(in.Sections["win.json"])
	if raw == "" {
		return badAll(in.Want, in.CollectedAt, "missing windows payload")
	}
	payload, err := protocol.ParseWinJSON([]byte(raw))
	if err != nil {
		return badAll(in.Want, in.CollectedAt, "invalid windows payload: "+err.Error())
	}
	present := map[string]bool{"os": true}
	for _, c := range payload.Collected {
		present[c] = true
	}

	var out []model.Sample
	for _, key := range in.Want {
		switch key {
		case model.ItemSysInfo:
			out = append(out, okSample(key, "", 0, "", in.CollectedAt, map[string]any{
				"caption": payload.OS.Caption,
				"version": payload.OS.Version,
			}))
		case model.ItemCPUUsage:
			if !present["cpu"] {
				out = append(out, badSample(key, "", in.CollectedAt, payloadError(payload, "cpu", "cpu not collected")))
				continue
			}
			v := payload.CPU.PercentProcessorTime
			if v < 0 {
				v = 0
			}
			if v > 100 {
				v = 100
			}
			out = append(out, okSample(key, "", v, "percent", in.CollectedAt, nil))
		case model.ItemMemUsage:
			if !present["mem"] {
				out = append(out, badSample(key, "", in.CollectedAt, payloadError(payload, "mem", "mem not collected")))
				continue
			}
			if payload.Mem.TotalKB == 0 {
				out = append(out, badSample(key, "", in.CollectedAt, "mem total is zero"))
				continue
			}
			free := payload.Mem.FreeKB
			if free > payload.Mem.TotalKB {
				free = payload.Mem.TotalKB
			}
			usage := float64(payload.Mem.TotalKB-free) / float64(payload.Mem.TotalKB) * 100
			out = append(out, okSample(key, "", usage, "percent", in.CollectedAt, map[string]any{
				"total_kb": payload.Mem.TotalKB,
				"free_kb":  payload.Mem.FreeKB,
			}))
		case model.ItemDiskUsage:
			if !present["disk"] {
				out = append(out, badSample(key, "", in.CollectedAt, payloadError(payload, "disk", "disk not collected")))
				continue
			}
			if len(payload.Disk) == 0 {
				out = append(out, badSample(key, "", in.CollectedAt, payloadError(payload, "disk", "no fixed disks found")))
				continue
			}
			for _, d := range payload.Disk {
				if d.Size == 0 {
					out = append(out, badSample(key, d.DeviceID, in.CollectedAt, "disk size is zero"))
					continue
				}
				free := d.FreeSpace
				if free > d.Size {
					free = d.Size
				}
				usage := float64(d.Size-free) / float64(d.Size) * 100
				out = append(out, okSample(key, d.DeviceID, usage, "percent", in.CollectedAt, map[string]any{
					"size": d.Size,
					"free": d.FreeSpace,
				}))
			}
		case model.ItemServiceState:
			if !present["svc"] {
				out = append(out, badSample(key, "", in.CollectedAt, "service state not collected"))
				continue
			}
			names := make([]string, 0, len(payload.Svc))
			for name := range payload.Svc {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				state := payload.Svc[name]
				value := 0.0
				if state == "Running" {
					value = 1
				}
				detail := map[string]any{"state": state}
				if payload.SvcErrors != nil {
					if e := payload.SvcErrors[name]; e != "" {
						detail["error"] = e
					}
				}
				out = append(out, okSample(key, name, value, "", in.CollectedAt, detail))
			}
		case model.ItemProcCount:
			if !present["proc_count"] {
				out = append(out, badSample(key, "", in.CollectedAt, "process count not collected"))
				continue
			}
			out = append(out, okSample(key, "", float64(payload.ProcCount), "count", in.CollectedAt, nil))
		case model.ItemCPULoad, model.ItemSwapUsage, model.ItemDiskInode, model.ItemDiskIO, model.ItemProcState:
			out = append(out, badSample(key, "", in.CollectedAt, "not supported on windows"))
		}
	}
	return out
}

func okSample(key model.ItemKey, instance string, value float64, unit string, at time.Time, detail map[string]any) model.Sample {
	if at.IsZero() {
		at = time.Now()
	}
	if unit == "" {
		unit = key.Unit()
	}
	return model.Sample{Key: key, Instance: instance, Value: value, Unit: unit, Status: model.SampleOK, CollectedAt: at, Detail: detail}
}

func badSample(key model.ItemKey, instance string, at time.Time, detail string) model.Sample {
	if at.IsZero() {
		at = time.Now()
	}
	return model.Sample{Key: key, Instance: instance, Unit: key.Unit(), Status: model.SampleBadData, CollectedAt: at, Detail: map[string]any{"error": detail}}
}

func badAll(want []model.ItemKey, at time.Time, detail string) []model.Sample {
	out := make([]model.Sample, 0, len(want))
	for _, key := range want {
		out = append(out, badSample(key, "", at, detail))
	}
	return out
}
func payloadError(p *protocol.WinPayload, key, fallback string) string {
	if p.Errors != nil {
		if e := p.Errors[key]; e != "" {
			return e
		}
	}
	return fallback
}

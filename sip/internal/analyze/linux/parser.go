package linux

import (
	"time"

	"sip/internal/analyze"
	"sip/internal/model"
)

// Parser Linux 解析器。
type Parser struct{}

// NewParser 创建 Linux 解析器。
func NewParser() *Parser { return &Parser{} }

// OS 返回 linux。
func (*Parser) OS() model.OSFamily { return model.OSLinux }

// Parse 按 want 解析各项；未配置项不产生样本。
func (*Parser) Parse(in analyze.Parsed) []model.Sample {
	var out []model.Sample
	if analyze.Wanted(in.Want, model.ItemSysInfo) {
		out = append(out, parseSysInfo(in)...)
	}
	if analyze.Wanted(in.Want, model.ItemCPULoad) {
		out = append(out, parseLoad(in)...)
	}
	if analyze.Wanted(in.Want, model.ItemCPUUsage) {
		out = append(out, parseCPU(in)...)
	}
	if analyze.Wanted(in.Want, model.ItemMemUsage) {
		out = append(out, parseMem(in)...)
	}
	if analyze.Wanted(in.Want, model.ItemSwapUsage) {
		out = append(out, parseSwap(in)...)
	}
	if analyze.Wanted(in.Want, model.ItemDiskUsage) {
		out = append(out, parseDiskUsage(in)...)
	}
	if analyze.Wanted(in.Want, model.ItemDiskInode) {
		out = append(out, parseDiskInode(in)...)
	}
	if analyze.Wanted(in.Want, model.ItemDiskIO) {
		out = append(out, parseDiskIO(in)...)
	}
	if analyze.Wanted(in.Want, model.ItemProcCount) {
		out = append(out, parseProcCount(in)...)
	}
	if analyze.Wanted(in.Want, model.ItemProcState) {
		out = append(out, parseProcState(in)...)
	}
	if analyze.Wanted(in.Want, model.ItemServiceState) {
		out = append(out, parseServiceState(in)...)
	}
	return out
}

func okSample(key model.ItemKey, instance string, value float64, unit string, at time.Time, detail map[string]any) model.Sample {
	if at.IsZero() {
		at = time.Now()
	}
	return model.Sample{Key: key, Instance: instance, Value: value, Unit: unit, Status: model.SampleOK, CollectedAt: at, Detail: detail}
}

func badSample(key model.ItemKey, instance string, at time.Time, detail string) model.Sample {
	if at.IsZero() {
		at = time.Now()
	}
	return model.Sample{
		Key:         key,
		Instance:    instance,
		Unit:        key.Unit(),
		Status:      model.SampleBadData,
		CollectedAt: at,
		Detail:      map[string]any{"error": detail},
	}
}

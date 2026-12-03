package linux

import (
	"strconv"
	"strings"

	"sip/internal/analyze"
	"sip/internal/model"
)

type dfRow struct {
	mount string
	total uint64
	used  uint64
	free  uint64
	pct   float64
}

func parseDiskUsage(in analyze.Parsed) []model.Sample {
	data, ok := in.Sections["df.usage"]
	if !ok || strings.TrimSpace(data) == "" {
		return []model.Sample{badSample(model.ItemDiskUsage, "", in.CollectedAt, "missing df output")}
	}
	rows := parseDF(data, in.Disks)
	if len(rows) == 0 {
		return []model.Sample{badSample(model.ItemDiskUsage, "", in.CollectedAt, "no mounted filesystems parsed")}
	}
	out := make([]model.Sample, 0, len(rows))
	for _, r := range rows {
		out = append(out, okSample(model.ItemDiskUsage, r.mount, r.pct, "percent", in.CollectedAt, map[string]any{
			"total_kb":     r.total,
			"used_kb":      r.used,
			"available_kb": r.free,
		}))
	}
	return out
}

func parseDiskInode(in analyze.Parsed) []model.Sample {
	data, ok := in.Sections["df.inode"]
	if !ok || strings.TrimSpace(data) == "" {
		return []model.Sample{badSample(model.ItemDiskInode, "", in.CollectedAt, "missing df -i output")}
	}
	rows := parseDF(data, in.Disks)
	if len(rows) == 0 {
		return []model.Sample{badSample(model.ItemDiskInode, "", in.CollectedAt, "no inode stats parsed")}
	}
	out := make([]model.Sample, 0, len(rows))
	for _, r := range rows {
		out = append(out, okSample(model.ItemDiskInode, r.mount, r.pct, "percent", in.CollectedAt, map[string]any{
			"inodes":   r.total,
			"iused":    r.used,
			"ifree":    r.free,
			"used_pct": r.pct,
		}))
	}
	return out
}

func parseDiskIO(in analyze.Parsed) []model.Sample {
	s1, ok1 := in.Sections["proc.diskstats.1"]
	s2, ok2 := in.Sections["proc.diskstats.2"]
	if !ok1 || !ok2 {
		return []model.Sample{badSample(model.ItemDiskIO, "", in.CollectedAt, "missing /proc/diskstats samples")}
	}
	m1, err := parseDiskstats(s1)
	if err != nil {
		return []model.Sample{badSample(model.ItemDiskIO, "", in.CollectedAt, err.Error())}
	}
	m2, err := parseDiskstats(s2)
	if err != nil {
		return []model.Sample{badSample(model.ItemDiskIO, "", in.CollectedAt, err.Error())}
	}
	gap := in.Gap.Seconds()
	if gap <= 0 {
		gap = 1
	}
	out := make([]model.Sample, 0, len(m2))
	for dev, cur := range m2 {
		prev, ok := m1[dev]
		if !ok {
			continue
		}
		dr := diffSectors(cur.sectorsRead, prev.sectorsRead)
		dw := diffSectors(cur.sectorsWritten, prev.sectorsWritten)
		bytes := float64(dr+dw) * 512
		out = append(out, okSample(model.ItemDiskIO, dev, bytes/gap, "B/s", in.CollectedAt, map[string]any{
			"sectors_read_delta":    dr,
			"sectors_written_delta": dw,
			"gap_seconds":           gap,
		}))
	}
	if len(out) == 0 {
		return []model.Sample{badSample(model.ItemDiskIO, "", in.CollectedAt, "no diskstats delta parsed")}
	}
	return out
}

func parseDF(data string, filter []string) []dfRow {
	wanted := map[string]bool{}
	for _, d := range filter {
		wanted[d] = true
	}
	var rows []dfRow
	for _, line := range strings.Split(data, "\n") {
		fields := strings.Fields(strings.TrimRight(line, "\r"))
		if len(fields) < 6 || fields[0] == "Filesystem" {
			continue
		}
		n := len(fields)
		mount := fields[n-1]
		if len(wanted) > 0 && !wanted[mount] {
			continue
		}
		total, err1 := strconv.ParseUint(fields[n-5], 10, 64)
		used, err2 := strconv.ParseUint(fields[n-4], 10, 64)
		free, err3 := strconv.ParseUint(fields[n-3], 10, 64)
		if err1 != nil || err2 != nil || err3 != nil || total == 0 {
			continue
		}
		pct := parsePercent(fields[n-2])
		if pct < 0 {
			pct = float64(used) / float64(total) * 100
		}
		rows = append(rows, dfRow{mount: mount, total: total, used: used, free: free, pct: pct})
	}
	return rows
}

func parsePercent(s string) float64 {
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "%"))
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v < 0 {
		return -1
	}
	return v
}

type diskStat struct {
	sectorsRead    uint64
	sectorsWritten uint64
}

func parseDiskstats(data string) (map[string]diskStat, error) {
	out := map[string]diskStat{}
	for _, line := range strings.Split(data, "\n") {
		fields := strings.Fields(strings.TrimRight(line, "\r"))
		if len(fields) < 14 {
			continue
		}
		name := fields[2]
		if skipDevice(name) {
			continue
		}
		sr, err1 := strconv.ParseUint(fields[5], 10, 64)
		sw, err2 := strconv.ParseUint(fields[9], 10, 64)
		if err1 != nil || err2 != nil {
			continue
		}
		out[name] = diskStat{sectorsRead: sr, sectorsWritten: sw}
	}
	if len(out) == 0 {
		return nil, errMissingField("diskstats")
	}
	return out, nil
}

func skipDevice(name string) bool {
	for _, prefix := range []string{"loop", "ram", "fd", "sr"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

func diffSectors(cur, prev uint64) uint64 {
	if cur >= prev {
		return cur - prev
	}
	return 0
}

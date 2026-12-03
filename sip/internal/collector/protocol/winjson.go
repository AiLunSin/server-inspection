package protocol

import "encoding/json"

// WinPayload 是 Windows 端 `ConvertTo-Json` 输出（design §5.4）。
type WinPayload struct {
	OS        WinOS             `json:"os"`
	CPU       WinCPU            `json:"cpu"`
	Mem       WinMem            `json:"mem"`
	Disk      []WinDisk         `json:"disk"`
	Svc       map[string]string `json:"svc"`
	SvcErrors map[string]string `json:"svc_errors"`
	Errors    map[string]string `json:"errors"`
	ProcCount int               `json:"proc_count"`
	Collected []string          `json:"collected"`
}

// WinOS 操作系统信息。
type WinOS struct {
	Caption string `json:"caption"`
	Version string `json:"version"`
}

// WinCPU 处理器使用率。
type WinCPU struct {
	PercentProcessorTime float64 `json:"percent_processor_time"`
}

// WinMem 内存（KB）。
type WinMem struct {
	TotalKB uint64 `json:"total_kb"`
	FreeKB  uint64 `json:"free_kb"`
}

// WinDisk 固定磁盘。
type WinDisk struct {
	DeviceID  string `json:"device_id"`
	Size      uint64 `json:"size"`
	FreeSpace uint64 `json:"free_space"`
}

// ParseWinJSON 解析 Windows 采集 JSON。
func ParseWinJSON(data []byte) (*WinPayload, error) {
	var p WinPayload
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

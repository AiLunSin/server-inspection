package model

// ItemKey 是采集项白名单键，对应 spec 5.1 与 design §2.2。
type ItemKey string

const (
	ItemCPUUsage     ItemKey = "cpu.usage"
	ItemCPULoad      ItemKey = "cpu.load"
	ItemMemUsage     ItemKey = "mem.usage"
	ItemSwapUsage    ItemKey = "swap.usage"
	ItemDiskUsage    ItemKey = "disk.usage"
	ItemDiskInode    ItemKey = "disk.inode"
	ItemDiskIO       ItemKey = "disk.io"
	ItemProcCount    ItemKey = "proc.count"
	ItemProcState    ItemKey = "proc.state"
	ItemServiceState ItemKey = "service.state"
	ItemSysInfo      ItemKey = "sys.info"
)

// AllItemKeys 返回全部受支持的采集项。
func AllItemKeys() []ItemKey {
	return []ItemKey{
		ItemCPUUsage,
		ItemCPULoad,
		ItemMemUsage,
		ItemSwapUsage,
		ItemDiskUsage,
		ItemDiskInode,
		ItemDiskIO,
		ItemProcCount,
		ItemProcState,
		ItemServiceState,
		ItemSysInfo,
	}
}

// Valid 判断采集项是否在白名单内。
func (k ItemKey) Valid() bool {
	for _, item := range AllItemKeys() {
		if k == item {
			return true
		}
	}
	return false
}

// IsInstance 判断采集项是否为数组型（需要 instance 区分）。
func (k ItemKey) IsInstance() bool {
	switch k {
	case ItemDiskUsage, ItemDiskInode, ItemDiskIO, ItemProcState, ItemServiceState:
		return true
	}
	return false
}

// Unit 返回采集项的默认单位。
func (k ItemKey) Unit() string {
	switch k {
	case ItemCPUUsage, ItemMemUsage, ItemSwapUsage, ItemDiskUsage, ItemDiskInode, ItemCPULoad:
		return "percent"
	case ItemDiskIO:
		return "B/s"
	case ItemProcCount:
		return "count"
	}
	return ""
}

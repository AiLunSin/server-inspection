package model

import "time"

// Sample 一条采集结果（spec 6.2）。
type Sample struct {
	HostID      string         `json:"host_id,omitempty"`
	Key         ItemKey        `json:"key"`
	Instance    string         `json:"instance,omitempty"`
	Value       float64        `json:"value"`
	Unit        string         `json:"unit,omitempty"`
	Status      SampleStatus   `json:"status"`
	CollectedAt time.Time      `json:"collected_at"`
	Detail      map[string]any `json:"detail,omitempty"`
}

// OK 判断样本是否采集成功。
func (s Sample) OK() bool { return s.Status == SampleOK }

// WithInstance 复制并设置实例名。
func (s Sample) WithInstance(instance string) Sample {
	s.Instance = instance
	return s
}

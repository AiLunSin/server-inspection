package model

import (
	"fmt"
	"time"
)

// Alert 告警记录（spec 6.5、design §2.3）。
type Alert struct {
	ID             string      `json:"id"`
	Fingerprint    string      `json:"fingerprint"`
	TaskID         string      `json:"task_id"`
	RunID          string      `json:"run_id"`
	HostID         string      `json:"host_id"`
	ItemKey        ItemKey     `json:"item_key"`
	Instance       string      `json:"instance,omitempty"`
	RuleID         string      `json:"rule_id"`
	Level          Severity    `json:"level"`
	Status         AlertStatus `json:"status"`
	SampleStatus   string      `json:"sample_status,omitempty"`
	Streak         int         `json:"streak"`
	Value          float64     `json:"value"`
	Threshold      string      `json:"threshold,omitempty"`
	FirstAt        time.Time   `json:"first_at"`
	LastAt         time.Time   `json:"last_at"`
	AckedAt        *time.Time  `json:"acked_at,omitempty"`
	ResolvedAt     *time.Time  `json:"resolved_at,omitempty"`
	LastNotifiedAt *time.Time  `json:"last_notified_at,omitempty"`
	NotifyError    string      `json:"notify_error,omitempty"`
}

// DisplayValue 用于 UI/通知展示：bad_data 等非数值状态不显示 0。
func (a Alert) DisplayValue() string {
	if a.SampleStatus != "" && a.SampleStatus != string(SampleOK) {
		return "—（" + a.SampleStatus + "）"
	}
	return fmt.Sprintf("%.1f", a.Value)
}

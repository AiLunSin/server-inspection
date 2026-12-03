package model

import "time"

// Alert 告警记录（spec 6.5、design §2.3）。
type Alert struct {
	ID             string      `json:"id"`
	Fingerprint    string      `json:"fingerprint"`
	RunID          string      `json:"run_id"`
	HostID         string      `json:"host_id"`
	ItemKey        ItemKey     `json:"item_key"`
	Instance       string      `json:"instance,omitempty"`
	RuleID         string      `json:"rule_id"`
	Level          Severity    `json:"level"`
	Status         AlertStatus `json:"status"`
	Value          float64     `json:"value"`
	Threshold      string      `json:"threshold,omitempty"`
	FirstAt        time.Time   `json:"first_at"`
	LastAt         time.Time   `json:"last_at"`
	AckedAt        *time.Time  `json:"acked_at,omitempty"`
	ResolvedAt     *time.Time  `json:"resolved_at,omitempty"`
	LastNotifiedAt *time.Time  `json:"last_notified_at,omitempty"`
	NotifyError    string      `json:"notify_error,omitempty"`
}

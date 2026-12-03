package notify

import (
	"context"
	"time"
)

// SchemaVersion 通知消息结构版本。
const SchemaVersion = "1"

// Notification 对外通知内容：只含巡检事实，禁止携带任何凭据。
type Notification struct {
	SchemaVersion string    `json:"schema_version"`
	Event         string    `json:"event"` // firing | repeat | resolved
	AlertID       string    `json:"alert_id"`
	TaskID        string    `json:"task_id"`
	HostID        string    `json:"host_id"`
	ItemKey       string    `json:"item_key"`
	Instance      string    `json:"instance,omitempty"`
	RuleID        string    `json:"rule_id"`
	Level         string    `json:"level"`
	Status        string    `json:"status"`
	Value         *float64  `json:"value,omitempty"`
	SampleStatus  string    `json:"sample_status,omitempty"`
	Threshold     string    `json:"threshold,omitempty"`
	Time          time.Time `json:"time"`
}

// Channel 是通知渠道契约。
type Channel interface {
	Name() string
	Send(ctx context.Context, n Notification) error
}

// NewMessage 构造带结构版本的通知。
func NewMessage(event, alertID, taskID, hostID, itemKey, instance, ruleID, level, status string, value *float64, threshold string, at time.Time) Notification {
	return Notification{
		SchemaVersion: SchemaVersion,
		Event:         event,
		AlertID:       alertID,
		TaskID:        taskID,
		HostID:        hostID,
		ItemKey:       itemKey,
		Instance:      instance,
		RuleID:        ruleID,
		Level:         level,
		Status:        status,
		Value:         value,
		Threshold:     threshold,
		Time:          at,
	}
}

// Float 返回 float64 指针，便于 Notification 省略非数值样本。
func Float(v float64) *float64 { return &v }

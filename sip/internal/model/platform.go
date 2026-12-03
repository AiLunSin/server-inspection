package model

import "time"

// User 平台账号（一期单管理员）。
type User struct {
	ID           string     `json:"id"`
	Username     string     `json:"username"`
	PasswordHash string     `json:"-"`
	Role         string     `json:"role"`
	CreatedAt    time.Time  `json:"created_at"`
	LastLoginAt  *time.Time `json:"last_login_at,omitempty"`
}

// Session 会话（只存 token 的 sha256）。
type Session struct {
	TokenHash string    `json:"-"`
	UserID    string    `json:"user_id"`
	ExpiresAt time.Time `json:"expires_at"`
}

// AuditEntry 审计记录（spec 4.3.5）。
type AuditEntry struct {
	ID     int64     `json:"id"`
	At     time.Time `json:"at"`
	Actor  string    `json:"actor"`
	Action string    `json:"action"`
	Target string    `json:"target"`
	Result string    `json:"result"`
	IP     string    `json:"ip"`
}

// MetricHourly 小时级 rollup（技术方案 §6.1）。
type MetricHourly struct {
	HostID   string    `json:"host_id"`
	ItemKey  ItemKey   `json:"item_key"`
	Instance string    `json:"instance,omitempty"`
	HourTS   time.Time `json:"hour_ts"`
	Avg      float64   `json:"avg"`
	Min      float64   `json:"min"`
	Max      float64   `json:"max"`
	N        int       `json:"n"`
}

// HostKey 主机指纹（TOFU，技术方案 §5.7）。
type HostKey struct {
	HostID      string    `json:"host_id"`
	KeyType     string    `json:"key_type"`
	Fingerprint string    `json:"fingerprint"`
	FirstSeenAt time.Time `json:"first_seen_at"`
}

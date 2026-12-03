package audit

import (
	"context"
	"log/slog"

	"sip/internal/model"
	"sip/internal/store"
)

// Recorder 写入关键操作审计（手动巡检、告警确认、配置加载、登录）。
type Recorder struct {
	store *store.Store
	log   *slog.Logger
}

// New 创建审计记录器。
func New(st *store.Store, log *slog.Logger) *Recorder { return &Recorder{store: st, log: log} }

// Record 写一条审计。
func (r *Recorder) Record(ctx context.Context, actor, action, target, result, ip string) {
	entry := model.AuditEntry{Actor: actor, Action: action, Target: target, Result: result, IP: ip}
	if err := r.store.AppendAudit(ctx, entry); err != nil && r.log != nil {
		r.log.Error("audit write failed", "action", action, "error", err)
	}
}

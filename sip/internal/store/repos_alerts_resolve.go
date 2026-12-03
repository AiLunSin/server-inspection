package store

import (
	"context"
	"strings"
	"time"

	"sip/internal/model"
)

// ResolveAlertsForTaskExceptHosts 把某任务中、不在当前目标主机集合内的活跃告警标记为 resolved。
// 用于配置文件删除主机/调整任务目标后的启动对账，避免告警永久悬挂。
func (s *Store) ResolveAlertsForTaskExceptHosts(ctx context.Context, taskID string, keepHosts []string, at time.Time) (int64, error) {
	query := `UPDATE alerts SET status = ?, resolved_at = ?, streak = 0
WHERE task_id = ? AND status != ?`
	args := []any{string(model.AlertResolved), ts(at), taskID, string(model.AlertResolved)}
	if len(keepHosts) > 0 {
		query += ` AND host_id NOT IN (?` + strings.Repeat(",?", len(keepHosts)-1) + `)`
		for _, h := range keepHosts {
			args = append(args, h)
		}
	}
	res, err := s.write.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, wrapStoreErr(err)
	}
	return res.RowsAffected()
}

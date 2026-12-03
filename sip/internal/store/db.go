package store

import (
	"context"
	"time"

	"sip/internal/model"
)

// MarkInterrupted 启动时把遗留 running 的 run 标记为 interrupted（spec 4.2.3、技术方案 §3.3-4）。
func (s *Store) MarkInterrupted(ctx context.Context) (int64, error) {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	res, err := s.write.ExecContext(ctx,
		`UPDATE runs SET status = ?, finished_at = ? WHERE status = ?`,
		string(model.RunInterrupted), now, string(model.RunRunning))
	if err != nil {
		return 0, wrapStoreErr(err)
	}
	return res.RowsAffected()
}

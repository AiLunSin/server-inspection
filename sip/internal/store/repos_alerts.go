package store

import (
	"context"
	"time"

	"sip/internal/model"
)

const alertSelect = `SELECT id, fingerprint, task_id, run_id, host_id, item_key, instance, rule_id,
 level, status, sample_status, streak, value, threshold, first_at, last_at, acked_at, resolved_at,
 last_notified_at, notify_error FROM alerts`

// FindAlertByFingerprint 按指纹读取告警（无则返回 nil）。
func (s *Store) FindAlertByFingerprint(ctx context.Context, fingerprint string) (*model.Alert, error) {
	row := s.read.QueryRowContext(ctx, alertSelect+` WHERE fingerprint = ?`, fingerprint)
	return scanAlert(row)
}

// ListAlertsByTask 返回某任务的全部告警。
func (s *Store) ListAlertsByTask(ctx context.Context, taskID string) ([]model.Alert, error) {
	rows, err := s.read.QueryContext(ctx, alertSelect+` WHERE task_id = ? ORDER BY last_at DESC`, taskID)
	if err != nil {
		return nil, wrapStoreErr(err)
	}
	defer rows.Close()
	var out []model.Alert
	for rows.Next() {
		a, err := scanAlert(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *a)
	}
	return out, rows.Err()
}

// MarkAlertNotified 记录成功推送时间并清除错误。
func (s *Store) MarkAlertNotified(ctx context.Context, id string, at time.Time) error {
	_, err := s.write.ExecContext(ctx, `UPDATE alerts SET last_notified_at = ?, notify_error = '' WHERE id = ?`, ts(at), id)
	return wrapStoreErr(err)
}

// SetAlertNotifyError 记录推送失败原因。
func (s *Store) SetAlertNotifyError(ctx context.Context, id, msg string) error {
	_, err := s.write.ExecContext(ctx, `UPDATE alerts SET notify_error = ? WHERE id = ?`, msg, id)
	return wrapStoreErr(err)
}

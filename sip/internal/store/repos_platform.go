package store

import (
	"context"
	"database/sql"
	"time"

	"sip/internal/model"
)

// CountUsers 用于首启生成管理员口令。
func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var n int
	if err := s.read.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&n); err != nil {
		return 0, wrapStoreErr(err)
	}
	return n, nil
}

// CreateUser 创建账号。
func (s *Store) CreateUser(ctx context.Context, u model.User) error {
	_, err := s.write.ExecContext(ctx, `
INSERT INTO users (id, username, password_hash, role, created_at)
VALUES (?, ?, ?, ?, ?)`, u.ID, u.Username, u.PasswordHash, u.Role, ts(u.CreatedAt))
	return wrapStoreErr(err)
}

// FindUserByUsername 按用户名查询。
func (s *Store) FindUserByUsername(ctx context.Context, username string) (*model.User, error) {
	row := s.read.QueryRowContext(ctx, `
SELECT id, username, password_hash, role, created_at, last_login_at FROM users WHERE username = ?`, username)
	var u model.User
	var created string
	var last sql.NullString
	if err := row.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Role, &created, &last); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, wrapStoreErr(err)
	}
	u.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	u.LastLoginAt = parseNullTime(last)
	return &u, nil
}

// TouchLogin 更新最近登录时间。
func (s *Store) TouchLogin(ctx context.Context, id string, at time.Time) error {
	_, err := s.write.ExecContext(ctx, `UPDATE users SET last_login_at = ? WHERE id = ?`, ts(at), id)
	return wrapStoreErr(err)
}

// CreateSession 写入会话（只存 token hash）。
func (s *Store) CreateSession(ctx context.Context, sess model.Session) error {
	_, err := s.write.ExecContext(ctx, `
INSERT INTO sessions (token_hash, user_id, expires_at) VALUES (?, ?, ?)`,
		sess.TokenHash, sess.UserID, ts(sess.ExpiresAt))
	return wrapStoreErr(err)
}

// GetSession 读取会话。
func (s *Store) GetSession(ctx context.Context, tokenHash string) (*model.Session, error) {
	row := s.read.QueryRowContext(ctx, `SELECT token_hash, user_id, expires_at FROM sessions WHERE token_hash = ?`, tokenHash)
	var sess model.Session
	var exp string
	if err := row.Scan(&sess.TokenHash, &sess.UserID, &exp); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, wrapStoreErr(err)
	}
	sess.ExpiresAt, _ = time.Parse(time.RFC3339Nano, exp)
	return &sess, nil
}

// DeleteSession 删除会话。
func (s *Store) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := s.write.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash)
	return wrapStoreErr(err)
}

// DeleteExpiredSessions 清理过期会话。
func (s *Store) DeleteExpiredSessions(ctx context.Context, now time.Time) (int64, error) {
	res, err := s.write.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at < ?`, ts(now))
	if err != nil {
		return 0, wrapStoreErr(err)
	}
	return res.RowsAffected()
}

// AppendAudit 写审计（spec 4.3.5）。
func (s *Store) AppendAudit(ctx context.Context, e model.AuditEntry) error {
	if e.At.IsZero() {
		e.At = time.Now()
	}
	_, err := s.write.ExecContext(ctx, `
INSERT INTO audit_logs (at, actor, action, target, result, ip) VALUES (?, ?, ?, ?, ?, ?)`,
		ts(e.At), e.Actor, e.Action, e.Target, e.Result, e.IP)
	return wrapStoreErr(err)
}

// ListAudit 返回最近审计记录。
func (s *Store) ListAudit(ctx context.Context, limit int) ([]model.AuditEntry, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.read.QueryContext(ctx, `
SELECT id, at, actor, action, target, result, ip FROM audit_logs ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, wrapStoreErr(err)
	}
	defer rows.Close()
	var out []model.AuditEntry
	for rows.Next() {
		var e model.AuditEntry
		var at string
		if err := rows.Scan(&e.ID, &at, &e.Actor, &e.Action, &e.Target, &e.Result, &e.IP); err != nil {
			return nil, wrapStoreErr(err)
		}
		e.At, _ = time.Parse(time.RFC3339Nano, at)
		out = append(out, e)
	}
	return out, rows.Err()
}

// UpsertAlert 按 fingerprint 幂等写入告警。
func (s *Store) UpsertAlert(ctx context.Context, a model.Alert) error {
	_, err := s.write.ExecContext(ctx, `
INSERT INTO alerts (id, fingerprint, task_id, run_id, host_id, item_key, instance, rule_id, level, status, sample_status, streak,
  value, threshold, first_at, last_at, acked_at, resolved_at, last_notified_at, notify_error)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(fingerprint) DO UPDATE SET
  task_id = excluded.task_id, run_id = excluded.run_id, level = excluded.level, status = excluded.status,
  sample_status = excluded.sample_status,
  streak = excluded.streak, value = excluded.value, threshold = excluded.threshold,
  first_at = excluded.first_at, last_at = excluded.last_at,
  acked_at = excluded.acked_at, resolved_at = excluded.resolved_at,
  last_notified_at = excluded.last_notified_at, notify_error = excluded.notify_error`,
		a.ID, a.Fingerprint, a.TaskID, a.RunID, a.HostID, string(a.ItemKey), a.Instance, a.RuleID,
		string(a.Level), string(a.Status), a.SampleStatus, a.Streak, a.Value, a.Threshold, ts(a.FirstAt), ts(a.LastAt),
		nullTime(a.AckedAt), nullTime(a.ResolvedAt), nullTime(a.LastNotifiedAt), a.NotifyError)
	return wrapStoreErr(err)
}

// ListAlerts 按最近时间倒序返回告警。
func (s *Store) ListAlerts(ctx context.Context, limit int) ([]model.Alert, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.read.QueryContext(ctx, `
SELECT id, fingerprint, task_id, run_id, host_id, item_key, instance, rule_id, level, status, sample_status, streak,
  value, threshold, first_at, last_at, acked_at, resolved_at, last_notified_at, notify_error
FROM alerts ORDER BY last_at DESC LIMIT ?`, limit)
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

// GetAlert 按 ID 读取告警。
func (s *Store) GetAlert(ctx context.Context, id string) (*model.Alert, error) {
	row := s.read.QueryRowContext(ctx, `
SELECT id, fingerprint, task_id, run_id, host_id, item_key, instance, rule_id, level, status, sample_status, streak,
  value, threshold, first_at, last_at, acked_at, resolved_at, last_notified_at, notify_error
FROM alerts WHERE id = ?`, id)
	return scanAlert(row)
}

func scanAlert(row rowScanner) (*model.Alert, error) {
	var a model.Alert
	var itemKey, level, status, sampleStatus, firstAt, lastAt string
	var acked, resolved, notified sql.NullString
	if err := row.Scan(&a.ID, &a.Fingerprint, &a.TaskID, &a.RunID, &a.HostID, &itemKey, &a.Instance,
		&a.RuleID, &level, &status, &sampleStatus, &a.Streak, &a.Value, &a.Threshold, &firstAt, &lastAt,
		&acked, &resolved, &notified, &a.NotifyError); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, wrapStoreErr(err)
	}
	a.ItemKey = model.ItemKey(itemKey)
	a.Level = model.Severity(level)
	a.Status = model.AlertStatus(status)
	a.SampleStatus = sampleStatus
	a.FirstAt, _ = time.Parse(time.RFC3339Nano, firstAt)
	a.LastAt, _ = time.Parse(time.RFC3339Nano, lastAt)
	a.AckedAt = parseNullTime(acked)
	a.ResolvedAt = parseNullTime(resolved)
	a.LastNotifiedAt = parseNullTime(notified)
	return &a, nil
}

// AckAlert 确认告警。
func (s *Store) AckAlert(ctx context.Context, id string, at time.Time) error {
	res, err := s.write.ExecContext(ctx, `
UPDATE alerts SET status = ?, acked_at = ? WHERE id = ? AND status IN (?, ?)`,
		string(model.AlertAcked), ts(at), id, string(model.AlertPending), string(model.AlertFiring))
	if err != nil {
		return wrapStoreErr(err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// CountAlertsByStatus 统计某状态告警数。
func (s *Store) CountAlertsByStatus(ctx context.Context, status model.AlertStatus) (int, error) {
	var n int
	if err := s.read.QueryRowContext(ctx, `SELECT COUNT(*) FROM alerts WHERE status = ?`, string(status)).Scan(&n); err != nil {
		return 0, wrapStoreErr(err)
	}
	return n, nil
}

// HostCount 主机总数。
func (s *Store) HostCount(ctx context.Context) (int, error) {
	var n int
	if err := s.read.QueryRowContext(ctx, `SELECT COUNT(*) FROM hosts`).Scan(&n); err != nil {
		return 0, wrapStoreErr(err)
	}
	return n, nil
}

// RunView 组装报告视图（runs + run_hosts + samples）。
func (s *Store) RunView(ctx context.Context, id string) (*model.RunView, error) {
	run, err := s.GetRun(ctx, id)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	if run == nil {
		return nil, nil
	}
	hostRuns, err := s.ListHostRuns(ctx, id)
	if err != nil {
		return nil, err
	}
	samples, err := s.ListSamplesByRun(ctx, id)
	if err != nil {
		return nil, err
	}
	return &model.RunView{Run: *run, HostRuns: hostRuns, Samples: samples}, nil
}

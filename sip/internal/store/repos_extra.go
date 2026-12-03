package store

import (
	"context"
	"database/sql"
	"time"

	"sip/internal/model"
)

// GetUserByID 按 ID 查询账号。
func (s *Store) GetUserByID(ctx context.Context, id string) (*model.User, error) {
	row := s.read.QueryRowContext(ctx, `
SELECT id, username, password_hash, role, created_at, last_login_at FROM users WHERE id = ?`, id)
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

// UpsertHostKey 记录 TOFU 指纹（技术方案 §5.7）。
func (s *Store) UpsertHostKey(ctx context.Context, hk model.HostKey) error {
	if hk.FirstSeenAt.IsZero() {
		hk.FirstSeenAt = time.Now()
	}
	_, err := s.write.ExecContext(ctx, `
INSERT INTO host_keys (host_id, key_type, fingerprint, first_seen_at)
VALUES (?, ?, ?, ?)
ON CONFLICT(host_id, key_type) DO UPDATE SET fingerprint = excluded.fingerprint`,
		hk.HostID, hk.KeyType, hk.Fingerprint, ts(hk.FirstSeenAt))
	return wrapStoreErr(err)
}

// ListHostKeys 返回已记录的指纹映射。
func (s *Store) ListHostKeys(ctx context.Context) (map[string]string, error) {
	rows, err := s.read.QueryContext(ctx, `SELECT host_id, key_type, fingerprint FROM host_keys`)
	if err != nil {
		return nil, wrapStoreErr(err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var hostID, keyType, fp string
		if err := rows.Scan(&hostID, &keyType, &fp); err != nil {
			return nil, wrapStoreErr(err)
		}
		out[hostID] = fp
	}
	return out, rows.Err()
}

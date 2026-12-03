package store

import (
	"context"
	"time"

	"sip/internal/model"
)

// RollupHour 把某小时内成功样本聚合到 metric_hourly（幂等）。
func (s *Store) RollupHour(ctx context.Context, hour time.Time) (int64, error) {
	h := hour.UTC().Truncate(time.Hour)
	from := ts(h)
	to := ts(h.Add(time.Hour))
	res, err := s.write.ExecContext(ctx, `
INSERT INTO metric_hourly (host_id, item_key, instance, hour_ts, avg, min, max, n)
SELECT s.host_id, s.item_key, s.instance, ?, AVG(s.value), MIN(s.value), MAX(s.value), COUNT(*)
FROM samples s JOIN runs r ON r.id = s.run_id
WHERE r.finished_at >= ? AND r.finished_at < ? AND s.status = 'ok'
GROUP BY s.host_id, s.item_key, s.instance
ON CONFLICT(host_id, item_key, instance, hour_ts) DO UPDATE SET
  avg = excluded.avg, min = excluded.min, max = excluded.max, n = excluded.n`,
		ts(h), from, to)
	if err != nil {
		return 0, wrapStoreErr(err)
	}
	return res.RowsAffected()
}

// PurgeSamplesBefore 删除早于 before 的明细样本。
func (s *Store) PurgeSamplesBefore(ctx context.Context, before time.Time) (int64, error) {
	res, err := s.write.ExecContext(ctx,
		`DELETE FROM samples WHERE run_id IN (SELECT id FROM runs WHERE finished_at < ?)`, ts(before))
	if err != nil {
		return 0, wrapStoreErr(err)
	}
	return res.RowsAffected()
}

// PurgeRollupsBefore 删除早于 before 的小时聚合。
func (s *Store) PurgeRollupsBefore(ctx context.Context, before time.Time) (int64, error) {
	res, err := s.write.ExecContext(ctx, `DELETE FROM metric_hourly WHERE hour_ts < ?`, ts(before))
	if err != nil {
		return 0, wrapStoreErr(err)
	}
	return res.RowsAffected()
}

// LatestHealthCounts 返回最近一次巡检中各健康评级的主机数。
func (s *Store) LatestHealthCounts(ctx context.Context) (map[model.Health]int, error) {
	rows, err := s.read.QueryContext(ctx, `
SELECT health, COUNT(*) FROM run_hosts
WHERE run_id = (SELECT id FROM runs ORDER BY planned_at DESC LIMIT 1)
GROUP BY health`)
	if err != nil {
		return nil, wrapStoreErr(err)
	}
	defer rows.Close()
	out := map[model.Health]int{}
	for rows.Next() {
		var health string
		var n int
		if err := rows.Scan(&health, &n); err != nil {
			return nil, wrapStoreErr(err)
		}
		out[model.Health(health)] = n
	}
	return out, rows.Err()
}

// ListMetricHourly 返回某主机从 since 起的小时聚合。
func (s *Store) ListMetricHourly(ctx context.Context, hostID string, since time.Time, limit int) ([]model.MetricHourly, error) {
	if limit <= 0 {
		limit = 200
	}
	rows, err := s.read.QueryContext(ctx, `
SELECT host_id, item_key, instance, hour_ts, avg, min, max, n
FROM metric_hourly WHERE host_id = ? AND hour_ts >= ? ORDER BY hour_ts ASC LIMIT ?`, hostID, ts(since), limit)
	if err != nil {
		return nil, wrapStoreErr(err)
	}
	defer rows.Close()
	var out []model.MetricHourly
	for rows.Next() {
		var m model.MetricHourly
		var key, hour string
		if err := rows.Scan(&m.HostID, &key, &m.Instance, &hour, &m.Avg, &m.Min, &m.Max, &m.N); err != nil {
			return nil, wrapStoreErr(err)
		}
		m.ItemKey = model.ItemKey(key)
		m.HourTS, _ = time.Parse(time.RFC3339Nano, hour)
		out = append(out, m)
	}
	return out, rows.Err()
}

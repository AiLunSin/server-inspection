package store

import (
	"context"
	"database/sql"
	"encoding/json"

	"strings"
	"time"

	"sip/internal/model"
)

func ts(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

func jsonList[T any](v []T) string {
	if v == nil {
		return "[]"
	}
	b, err := json.Marshal(v)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func jsonDetail(v map[string]any) string {
	if v == nil {
		return "{}"
	}
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}

func nullTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return ts(*t)
}

func parseNullTime(ns sql.NullString) *time.Time {
	if !ns.Valid || ns.String == "" {
		return nil
	}
	if t, err := time.Parse(time.RFC3339Nano, ns.String); err == nil {
		return &t
	}
	return nil
}

// UpsertHosts 把配置镜像写入 hosts（不是配置源）。
func (s *Store) UpsertHosts(ctx context.Context, hosts []model.Host) error {
	tx, err := s.write.BeginTx(ctx, nil)
	if err != nil {
		return wrapStoreErr(err)
	}
	now := ts(time.Now())
	for _, h := range hosts {
		enabled := 0
		if h.IsEnabled() {
			enabled = 1
		}
		_, err := tx.ExecContext(ctx, `
INSERT INTO hosts (id, name, address, port, os_family, auth_type, enabled, tags_json, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
  name = excluded.name, address = excluded.address, port = excluded.port,
  os_family = excluded.os_family, auth_type = excluded.auth_type,
  enabled = excluded.enabled, tags_json = excluded.tags_json`,
			h.ID(), h.Name, h.Address, h.EffectivePort(), string(h.OSFamily),
			h.Auth.Type, enabled, jsonList(h.Tags), now)
		if err != nil {
			_ = tx.Rollback()
			return wrapStoreErr(err)
		}
	}
	if err := tx.Commit(); err != nil {
		return wrapStoreErr(err)
	}
	return nil
}

// UpsertTasks 把任务配置镜像写入 tasks。
func (s *Store) UpsertTasks(ctx context.Context, tasks []model.Task, globalItems []model.ItemKey) error {
	tx, err := s.write.BeginTx(ctx, nil)
	if err != nil {
		return wrapStoreErr(err)
	}
	for _, t := range tasks {
		enabled := 0
		if t.IsEnabled() {
			enabled = 1
		}
		schedule := "interval:" + t.Interval
		if t.Cron != "" {
			schedule = "cron:" + t.Cron
		}
		tz := t.Timezone
		if tz == "" {
			tz = "Local"
		}
		_, err := tx.ExecContext(ctx, `
INSERT INTO tasks (id, name, cron_or_interval, timezone, enabled, items_json, targets_json, failed_as)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
  name = excluded.name, cron_or_interval = excluded.cron_or_interval,
  timezone = excluded.timezone, enabled = excluded.enabled,
  items_json = excluded.items_json, targets_json = excluded.targets_json,
  failed_as = excluded.failed_as`,
			t.ID, t.Name, schedule, tz, enabled,
			jsonList(t.EffectiveItems(globalItems)), jsonList(t.Targets), string(t.FailedSeverity()))
		if err != nil {
			_ = tx.Rollback()
			return wrapStoreErr(err)
		}
	}
	if err := tx.Commit(); err != nil {
		return wrapStoreErr(err)
	}
	return nil
}

// ListHosts 返回配置镜像中的主机。
func (s *Store) ListHosts(ctx context.Context) ([]model.Host, error) {
	rows, err := s.read.QueryContext(ctx, `
SELECT name, address, port, os_family, auth_type, enabled, tags_json FROM hosts ORDER BY name`)
	if err != nil {
		return nil, wrapStoreErr(err)
	}
	defer rows.Close()
	var out []model.Host
	for rows.Next() {
		var h model.Host
		var enabled int
		var tagsJSON, family, authType string
		if err := rows.Scan(&h.Name, &h.Address, &h.Port, &family, &authType, &enabled, &tagsJSON); err != nil {
			return nil, wrapStoreErr(err)
		}
		h.OSFamily = model.OSFamily(family)
		h.Auth.Type = authType
		e := enabled != 0
		h.Enabled = &e
		_ = json.Unmarshal([]byte(tagsJSON), &h.Tags)
		out = append(out, h)
	}
	return out, rows.Err()
}

// ListTasks 返回配置镜像中的任务。
func (s *Store) ListTasks(ctx context.Context) ([]model.Task, error) {
	rows, err := s.read.QueryContext(ctx, `
SELECT id, name, cron_or_interval, timezone, enabled, items_json, targets_json, failed_as
FROM tasks ORDER BY id`)
	if err != nil {
		return nil, wrapStoreErr(err)
	}
	defer rows.Close()
	var out []model.Task
	for rows.Next() {
		var t model.Task
		var schedule, failed string
		var enabled int
		var itemsJSON, targetsJSON string
		if err := rows.Scan(&t.ID, &t.Name, &schedule, &t.Timezone, &enabled, &itemsJSON, &targetsJSON, &failed); err != nil {
			return nil, wrapStoreErr(err)
		}
		e := enabled != 0
		t.Enabled = &e
		t.FailedAs = model.ParseSeverity(failed)
		if strings.HasPrefix(schedule, "cron:") {
			t.Cron = strings.TrimPrefix(schedule, "cron:")
		} else {
			t.Interval = strings.TrimPrefix(schedule, "interval:")
		}
		_ = json.Unmarshal([]byte(itemsJSON), &t.Items)
		_ = json.Unmarshal([]byte(targetsJSON), &t.Targets)
		out = append(out, t)
	}
	return out, rows.Err()
}

// CreateRun 创建一次巡检；重复 (task_id, planned_at) 会返回错误。
func (s *Store) CreateRun(ctx context.Context, r model.Run) error {
	_, err := s.write.ExecContext(ctx, `
INSERT INTO runs (id, task_id, trigger, planned_at, started_at, status, overall, host_total, host_ok, host_fail)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.ID, r.TaskID, string(r.Trigger), ts(r.PlannedAt), ts(r.StartedAt), string(r.Status),
		string(r.Overall), r.HostTotal, r.HostOK, r.HostFail)
	return wrapStoreErr(err)
}

// MarkRunFinished 更新 run 的终态与统计。
func (s *Store) MarkRunFinished(ctx context.Context, id string, overall model.Health, ok, fail int, at time.Time) error {
	_, err := s.write.ExecContext(ctx, `
UPDATE runs SET status = ?, overall = ?, host_ok = ?, host_fail = ?, finished_at = ? WHERE id = ?`,
		string(model.RunFinished), string(overall), ok, fail, ts(at), id)
	return wrapStoreErr(err)
}

// MarkRunStatus 仅更新状态（missed/interrupted）。
func (s *Store) MarkRunStatus(ctx context.Context, id string, status model.RunStatus, at time.Time) error {
	_, err := s.write.ExecContext(ctx, `UPDATE runs SET status = ?, finished_at = ? WHERE id = ?`, string(status), ts(at), id)
	return wrapStoreErr(err)
}

// UpsertHostRun 幂等写入单主机结果。
func (s *Store) UpsertHostRun(ctx context.Context, hr model.HostRun) error {
	_, err := s.write.ExecContext(ctx, `
INSERT INTO run_hosts (run_id, host_id, status, health, error_code, error_msg, duration_ms)
VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(run_id, host_id) DO UPDATE SET
  status = excluded.status, health = excluded.health, error_code = excluded.error_code,
  error_msg = excluded.error_msg, duration_ms = excluded.duration_ms`,
		hr.RunID, hr.HostID, hr.Status, string(hr.Health), hr.ErrorCode, hr.ErrorMsg, hr.DurationMS)
	return wrapStoreErr(err)
}

// BatchInsertSamples 单事务批量写入 samples（spec 6.2、技术方案 §5.5 幂等）。
func (s *Store) BatchInsertSamples(ctx context.Context, runID, hostID string, samples []model.Sample) error {
	if len(samples) == 0 {
		return nil
	}
	tx, err := s.write.BeginTx(ctx, nil)
	if err != nil {
		return wrapStoreErr(err)
	}
	stmt, err := tx.PrepareContext(ctx, `
INSERT INTO samples (run_id, host_id, item_key, instance, value, unit, status, collected_at, detail_json)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(run_id, host_id, item_key, instance) DO UPDATE SET
  value = excluded.value, unit = excluded.unit, status = excluded.status,
  collected_at = excluded.collected_at, detail_json = excluded.detail_json`)
	if err != nil {
		_ = tx.Rollback()
		return wrapStoreErr(err)
	}
	defer stmt.Close()
	for _, smp := range samples {
		if smp.CollectedAt.IsZero() {
			smp.CollectedAt = time.Now()
		}
		if _, err := stmt.ExecContext(ctx, runID, hostID, string(smp.Key), smp.Instance,
			smp.Value, smp.Unit, string(smp.Status), ts(smp.CollectedAt), jsonDetail(smp.Detail)); err != nil {
			_ = tx.Rollback()
			return wrapStoreErr(err)
		}
	}
	if err := tx.Commit(); err != nil {
		return wrapStoreErr(err)
	}
	return nil
}

// GetRun 读取一次 run。
func (s *Store) GetRun(ctx context.Context, id string) (*model.Run, error) {
	row := s.read.QueryRowContext(ctx, `
SELECT id, task_id, trigger, planned_at, started_at, finished_at, status, overall, host_total, host_ok, host_fail
FROM runs WHERE id = ?`, id)
	return scanRun(row)
}

// LatestRun 返回最近一次 run。
func (s *Store) LatestRun(ctx context.Context) (*model.Run, error) {
	row := s.read.QueryRowContext(ctx, `
SELECT id, task_id, trigger, planned_at, started_at, finished_at, status, overall, host_total, host_ok, host_fail
FROM runs ORDER BY planned_at DESC LIMIT 1`)
	r, err := scanRun(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return r, err
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanRun(row rowScanner) (*model.Run, error) {
	var r model.Run
	var trigger, status, overall string
	var plannedAt, startedAt string
	var finishedAt sql.NullString
	if err := row.Scan(&r.ID, &r.TaskID, &trigger, &plannedAt, &startedAt, &finishedAt, &status, &overall, &r.HostTotal, &r.HostOK, &r.HostFail); err != nil {
		if err == sql.ErrNoRows {
			return nil, err
		}
		return nil, wrapStoreErr(err)
	}
	r.Trigger = model.Trigger(trigger)
	r.Status = model.RunStatus(status)
	r.Overall = model.Health(overall)
	r.PlannedAt, _ = time.Parse(time.RFC3339Nano, plannedAt)
	r.StartedAt, _ = time.Parse(time.RFC3339Nano, startedAt)
	r.FinishedAt = parseNullTime(finishedAt)
	return &r, nil
}

// ListRuns 返回最近的 run 列表（倒序分页）。
func (s *Store) ListRuns(ctx context.Context, limit, offset int) ([]model.Run, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.read.QueryContext(ctx, `
SELECT id, task_id, trigger, planned_at, started_at, finished_at, status, overall, host_total, host_ok, host_fail
FROM runs ORDER BY planned_at DESC LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, wrapStoreErr(err)
	}
	defer rows.Close()
	var out []model.Run
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

// ListHostRuns 返回一次 run 的主机结果。
func (s *Store) ListHostRuns(ctx context.Context, runID string) ([]model.HostRun, error) {
	rows, err := s.read.QueryContext(ctx, `
SELECT run_id, host_id, status, health, error_code, error_msg, duration_ms
FROM run_hosts WHERE run_id = ? ORDER BY host_id`, runID)
	if err != nil {
		return nil, wrapStoreErr(err)
	}
	defer rows.Close()
	var out []model.HostRun
	for rows.Next() {
		var hr model.HostRun
		var health string
		if err := rows.Scan(&hr.RunID, &hr.HostID, &hr.Status, &health, &hr.ErrorCode, &hr.ErrorMsg, &hr.DurationMS); err != nil {
			return nil, wrapStoreErr(err)
		}
		hr.Health = model.Health(health)
		out = append(out, hr)
	}
	return out, rows.Err()
}

// ListSamplesByRun 返回一次 run 的全部样本。
func (s *Store) ListSamplesByRun(ctx context.Context, runID string) ([]model.Sample, error) {
	rows, err := s.read.QueryContext(ctx, `
SELECT host_id, item_key, instance, value, unit, status, collected_at, detail_json
FROM samples WHERE run_id = ? ORDER BY host_id, item_key, instance`, runID)
	if err != nil {
		return nil, wrapStoreErr(err)
	}
	defer rows.Close()
	var out []model.Sample
	for rows.Next() {
		var smp model.Sample
		var key, unit, status, collectedAt, detail string
		if err := rows.Scan(&smp.HostID, &key, &smp.Instance, &smp.Value, &unit, &status, &collectedAt, &detail); err != nil {
			return nil, wrapStoreErr(err)
		}
		smp.Key = model.ItemKey(key)
		smp.Unit = unit
		smp.Status = model.SampleStatus(status)
		smp.CollectedAt, _ = time.Parse(time.RFC3339Nano, collectedAt)
		if detail != "" {
			_ = json.Unmarshal([]byte(detail), &smp.Detail)
		}
		out = append(out, smp)
	}
	return out, rows.Err()
}

func validateItemKey(v string) bool { return model.ItemKey(v).Valid() }

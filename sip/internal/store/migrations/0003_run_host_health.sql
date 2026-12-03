-- 0003_run_host_health.sql — 主机级健康评级，供总览统计与主机详情（T28）

ALTER TABLE run_hosts ADD COLUMN health TEXT NOT NULL DEFAULT 'unknown';

CREATE INDEX IF NOT EXISTS idx_run_hosts_run_health ON run_hosts (run_id, health);
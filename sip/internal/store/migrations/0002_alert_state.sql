-- 0002_alert_state.sql — 告警状态机需要的任务归属与连续命中计数（T25）

ALTER TABLE alerts ADD COLUMN task_id TEXT NOT NULL DEFAULT '';
ALTER TABLE alerts ADD COLUMN streak INTEGER NOT NULL DEFAULT 0;

CREATE INDEX IF NOT EXISTS idx_alerts_task ON alerts (task_id, status);
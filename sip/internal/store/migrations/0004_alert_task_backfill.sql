-- 0004_alert_task_backfill.sql — v1 旧告警回填任务归属与连续计数（T39）

UPDATE alerts
SET task_id = COALESCE((SELECT r.task_id FROM runs r WHERE r.id = alerts.run_id), '')
WHERE task_id = '';

UPDATE alerts
SET streak = 1
WHERE streak = 0 AND status != 'resolved';
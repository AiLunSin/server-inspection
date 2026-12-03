-- 0005_alert_sample_status.sql — 告警记录采集状态，区分 bad_data 与数值（通知体与 UI）

ALTER TABLE alerts ADD COLUMN sample_status TEXT NOT NULL DEFAULT '';
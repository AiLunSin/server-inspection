-- 0001_init.sql — 初始 schema（design §2.3.2、T07）

CREATE TABLE IF NOT EXISTS hosts (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    address     TEXT NOT NULL,
    port        INTEGER NOT NULL DEFAULT 22,
    os_family   TEXT NOT NULL,
    auth_type   TEXT NOT NULL,
    enabled     INTEGER NOT NULL DEFAULT 1,
    tags_json   TEXT NOT NULL DEFAULT '[]',
    created_at  TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS tasks (
    id               TEXT PRIMARY KEY,
    name             TEXT NOT NULL,
    cron_or_interval TEXT NOT NULL,
    timezone         TEXT NOT NULL,
    enabled          INTEGER NOT NULL DEFAULT 1,
    items_json       TEXT NOT NULL DEFAULT '[]',
    targets_json     TEXT NOT NULL DEFAULT '[]',
    failed_as        TEXT NOT NULL DEFAULT 'critical'
);

CREATE TABLE IF NOT EXISTS host_keys (
    host_id      TEXT NOT NULL,
    key_type     TEXT NOT NULL,
    fingerprint  TEXT NOT NULL,
    first_seen_at TEXT NOT NULL,
    PRIMARY KEY (host_id, key_type)
);

CREATE TABLE IF NOT EXISTS runs (
    id          TEXT PRIMARY KEY,
    task_id     TEXT NOT NULL,
    trigger     TEXT NOT NULL,
    planned_at  TEXT NOT NULL,
    started_at  TEXT NOT NULL,
    finished_at TEXT,
    status      TEXT NOT NULL,
    overall     TEXT NOT NULL DEFAULT 'unknown',
    host_total  INTEGER NOT NULL DEFAULT 0,
    host_ok     INTEGER NOT NULL DEFAULT 0,
    host_fail   INTEGER NOT NULL DEFAULT 0,
    UNIQUE (task_id, planned_at)
);

CREATE TABLE IF NOT EXISTS run_hosts (
    run_id      TEXT NOT NULL,
    host_id     TEXT NOT NULL,
    status      TEXT NOT NULL,
    error_code  TEXT NOT NULL DEFAULT '',
    error_msg   TEXT NOT NULL DEFAULT '',
    duration_ms INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (run_id, host_id)
);

CREATE TABLE IF NOT EXISTS samples (
    run_id       TEXT NOT NULL,
    host_id      TEXT NOT NULL,
    item_key     TEXT NOT NULL,
    instance     TEXT NOT NULL DEFAULT '',
    value        REAL NOT NULL DEFAULT 0,
    unit         TEXT NOT NULL DEFAULT '',
    status       TEXT NOT NULL,
    collected_at TEXT NOT NULL,
    detail_json  TEXT NOT NULL DEFAULT '{}',
    PRIMARY KEY (run_id, host_id, item_key, instance)
);

CREATE TABLE IF NOT EXISTS metric_hourly (
    host_id  TEXT NOT NULL,
    item_key TEXT NOT NULL,
    instance TEXT NOT NULL DEFAULT '',
    hour_ts  TEXT NOT NULL,
    avg      REAL NOT NULL DEFAULT 0,
    min      REAL NOT NULL DEFAULT 0,
    max      REAL NOT NULL DEFAULT 0,
    n        INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (host_id, item_key, instance, hour_ts)
);

CREATE TABLE IF NOT EXISTS alerts (
    id               TEXT PRIMARY KEY,
    fingerprint      TEXT NOT NULL UNIQUE,
    run_id           TEXT NOT NULL DEFAULT '',
    host_id          TEXT NOT NULL,
    item_key         TEXT NOT NULL,
    instance         TEXT NOT NULL DEFAULT '',
    rule_id          TEXT NOT NULL DEFAULT '',
    level            TEXT NOT NULL,
    status           TEXT NOT NULL,
    value            REAL NOT NULL DEFAULT 0,
    threshold        TEXT NOT NULL DEFAULT '',
    first_at         TEXT NOT NULL,
    last_at          TEXT NOT NULL,
    acked_at         TEXT,
    resolved_at      TEXT,
    last_notified_at TEXT,
    notify_error     TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS users (
    id            TEXT PRIMARY KEY,
    username      TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    role          TEXT NOT NULL DEFAULT 'admin',
    created_at    TEXT NOT NULL,
    last_login_at TEXT
);

CREATE TABLE IF NOT EXISTS sessions (
    token_hash TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL,
    expires_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS audit_logs (
    id     INTEGER PRIMARY KEY AUTOINCREMENT,
    at     TEXT NOT NULL,
    actor  TEXT NOT NULL DEFAULT '',
    action TEXT NOT NULL,
    target TEXT NOT NULL DEFAULT '',
    result TEXT NOT NULL DEFAULT '',
    ip     TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS settings (
    k TEXT PRIMARY KEY,
    v TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_samples_run ON samples (run_id, host_id);
CREATE INDEX IF NOT EXISTS idx_metric_hourly_host ON metric_hourly (host_id, hour_ts);
CREATE INDEX IF NOT EXISTS idx_alerts_status ON alerts (status, last_at);
CREATE INDEX IF NOT EXISTS idx_runs_task ON runs (task_id, planned_at DESC);
CREATE INDEX IF NOT EXISTS idx_audit_at ON audit_logs (at DESC);
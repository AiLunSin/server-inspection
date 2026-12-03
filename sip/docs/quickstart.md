# Quick start

**English** · [简体中文](./quickstart.zh-CN.md)

The commands below assume the working directory is `sip/`. Back to the [README](../../README.md).

## 1. Run the demo (first result in five minutes)

```bash
go run ./cmd/sip --demo
```

Expected output:

```text
初始管理员账号: admin
初始密码: demo
SIP 演示模式已启动: http://127.0.0.1:8080
```

Open <http://127.0.0.1:8080> and log in as `admin` / `demo`. The seed data contains two hosts, three runs and three alerts in different states.

Set `SIP_DEMO_PASSWORD` to use a different demo password.

## 2. Connect real hosts

```bash
cp examples/config.yaml config.yaml
```

At minimum, edit `address` and `auth` under `hosts`, and `tasks[].targets`. Password authentication must be injected through environment variables:

```bash
export WIN_DB01_PASS='your-password'
export SIP_ADMIN_PASSWORD='choose-a-strong-password'
```

On Windows PowerShell, use `$env:WIN_DB01_PASS="your-password"`; the variable only lives in the current window.

Start the server:

```bash
go run ./cmd/sip --config config.yaml
```

The SQLite file is created at `storage.path` (default `./data/sip.db`) on first start.

## 3. Verify

```bash
curl -s http://127.0.0.1:8080/healthz        # ok
curl -s http://127.0.0.1:8080/readyz         # ready
```

Notification channels can be checked without starting the server or waiting for an inspection:

```bash
go run ./cmd/sip notify test --config config.yaml
```

Each channel prints one line, `[ OK ] webhook (8ms)` or `[ OK ] smtp (1203ms)`. A failed channel prints the reason and exits with code 1; the same reason is stored in the alert's `notify_error` field (database only, not shown in the UI). The command sends one synthetic event (`event=test`) and writes nothing to the database.

Pages available after login:

- `/` overview of healthy / warning / critical hosts
- `/hosts` host list; the detail page shows a 7-day trend
- `/runs` run history; each run exports to Markdown or HTML
- `/alerts` alerts and acknowledgement

## 4. Trigger an inspection

Outside the schedule, trigger a run from the report page with `POST /tasks/{id}/run`, or wait for cron / interval. The scheduler records trigger, missed, overlap_skip and error events in the audit log.

## 5. Troubleshooting

| Symptom | What to check |
|---|---|
| `E_CONFIG_MISSING` on startup | Verify the `--config` path |
| `E_CONFIG_INVALID_VALUE` on startup | Fix the reported field; `disks` accepts `/` and `C:` |
| Host reports `E_AUTH` | Check key permissions and user name; passwords must come from `*_env` |
| Host reports `E_HOSTKEY_MISMATCH` | The host key changed. Confirm a reinstall or a man-in-the-middle, then update `known_hosts` |
| Windows reports `E_WIN_NO_SSHD` | Enable OpenSSH Server and PowerShell on the target |
| Alerts are not delivered | Check `notify`; the failure is recorded in `alerts.notify_error` |
| `E_PORT_IN_USE` | Use `--listen :port` or change `server.listen` |

## 6. Data and retention

- Detail samples: 30 days by default (`storage.retention.detail_days`)
- Hourly rollups: 365 days by default (`storage.retention.rollup_days`)
- A maintenance job runs every minute; it rolls up the previous hour after the hour boundary and purges expired data after 03:00 each day

## 7. Verified and unverified environments

Verified on a development machine:

- Linux collection: Alpine 3.21 + OpenSSH 9.9 in QEMU over real TCP/SSH, covering `cpu.usage`, `mem.usage`, `disk.usage`, `proc.count` and `service.state`. Host keys were trusted on first use and reused from the database, so the second run did not re-trust them.
- Windows collection on real Win32-OpenSSH 9.5 with a network logon token: CPU via `GetSystemTimes`, memory via `GlobalMemoryStatusEx`, disks via `DriveInfo`; all five items returned `ok`. `Winmgmt` was reported as `AccessDenied` instead of `NotFound` and did not alert under the default rules; `Spooler` was `Running`.
- Implementation constraints found against a real sshd:
  - Scripts go through stdin (`powershell -Command -`) because cmd caps the command line at 8191 characters.
  - Script templates stay pure ASCII. When PowerShell 5.1 decodes non-ASCII comments as ANSI, a trailing byte can become a line continuation and swallow the next statement, which shows up as a silently missing service.
- Alert path: threshold hit → Webhook (`X-Sip-Signature` HMAC-SHA256 verified) → SMTP (implicit TLS on 465, received by a local TLS listener).
- Real SMTP delivery (2026-12-04): QQ Mail personal account, `smtp.qq.com:465`, implicit TLS with an app password. `sip notify test` delivered in 1.46s; the recipient confirmed the message arrived with intact subject and body.
- Real public webhook endpoint (2026-12-04): `webhook.site` received an HTTP/2 POST (265-byte JSON) with `X-Sip-Event: test` and `X-Sip-Signature: sha256=...`. The signature was recomputed over the raw body with an independent implementation (PowerShell `HMACSHA256`) and matched.
- Failure isolation, retries and timeouts are covered by the unit and integration tests run by `scripts/gate.sh`.

Not yet verified on a development machine; bring your own environment:

- Enterprise mail gateways such as `smtp.exmail.qq.com`: domain policy, sender alignment and IP allowlists need to be confirmed on site. The QQ Mail personal account only covers the "public SMTP + app password + implicit TLS on 465" path.
- Internal endpoints with custom authentication (token headers, source IP allowlists). The public endpoint used above had no authentication.

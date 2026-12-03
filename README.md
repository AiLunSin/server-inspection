# SIP

**Server inspection over a read-only SSH account. No agent, no exporter, no runtime on the target hosts.**

[![ci](https://github.com/AiLunSin/server-inspection/actions/workflows/ci.yml/badge.svg)](https://github.com/AiLunSin/server-inspection/actions/workflows/ci.yml)
[![go](https://img.shields.io/badge/go-1.26%2B-00ADD8.svg)](./sip/go.mod)
[![tests](https://img.shields.io/badge/tests-114-2ea44f.svg)](#development)
[![license](https://img.shields.io/badge/license-MIT-blue.svg)](./LICENSE)

**English** · [简体中文](./README.zh-CN.md)

SIP connects to Linux and Windows machines over SSH, pulls raw counters from `/proc`, `df` and the Win32 API, grades every host against per-item thresholds, and turns the run into a report you can open in a browser, export, or alert on. It ships as one Go binary with an embedded SQLite database; the machines being inspected are left untouched.

## Contents

- [Why](#why)
- [Who it is for](#who-it-is-for)
- [Collected items](#collected-items)
- [How it works](#how-it-works)
- [Quick start](#quick-start)
- [Configuration](#configuration)
- [Alerts](#alerts)
- [HTTP API](#http-api)
- [Limits](#limits)
- [Status](#status)
- [Documentation](#documentation)
- [Development](#development)
- [License](#license)

## Why

A routine health check on 50 servers usually means picking one of three options, each with its own bill:

| Option | What it costs |
|---|---|
| Install an agent / exporter on every host | Install, upgrade and open a port on every machine; Windows makes it worse |
| Run a full monitoring stack | Prometheus + Grafana + a rule set before you can answer "how full is this disk" |
| SSH in and type commands by hand | Not reproducible, and nobody looks twice |

SIP takes a fourth path: the platform holds a read-only credential and pulls the data itself. The remote side only reads files and prints counters — no parsing, no `awk`, no decisions. Parsing, grading and alerting all happen locally, so distribution quirks cannot leak into the scoring rules, and the target hosts need zero changes.

The output is deliberately a verdict, not a dashboard: each run ends with a health rating per host and the item-level samples behind it.

## Who it is for

| Your situation | Verdict |
|---|---|
| Dozens of hosts with SSH access, nothing installable | A good fit — this is the design target |
| You want a pass/fail verdict, not another graph | A good fit — the output is a graded report |
| 200+ hosts, or sub-minute metrics | Not a fit — SSH handshakes eat the collection budget |
| Long-term time series, dashboards, an alert rule engine | Not a Prometheus replacement |
| Remote command execution or config management | Out of scope — the channel is read-only |
| Embedded PDF reports | Export HTML and print it |

## Collected items

| Item | Linux | Windows | Source |
|---|:---:|:---:|---|
| `cpu.usage` | ✓ | ✓ | Two `/proc/stat` samples, 500ms apart; `GetSystemTimes` |
| `cpu.load` | ✓ | | `/proc/loadavg` |
| `mem.usage` | ✓ | ✓ | `/proc/meminfo`; `GlobalMemoryStatusEx` |
| `swap.usage` | ✓ | | `/proc/meminfo` |
| `disk.usage` | ✓ | ✓ | `df -Pk`; `DriveInfo` |
| `disk.inode` | ✓ | | `df -Pki` |
| `disk.io` | ✓ | | Two `/proc/diskstats` samples |
| `proc.count` | ✓ | ✓ | `ps -e`; `Get-Process` |
| `proc.state` | ✓ | | `pgrep -fc` per configured process |
| `service.state` | ✓ | ✓ | `systemctl is-active`; `Get-Service` |
| `sys.info` | ✓ | ✓ | `uname -srm`; `Environment.OSVersion` |

Windows collection returns JSON parsed on the platform side. It uses the Win32/.NET APIs rather than CIM, because `sshd` may run under a network logon token where `Get-CimInstance` fails with access denied.

## How it works

```
config.yaml
    │
    ▼
scheduler ──► SSH pool (10 hosts in flight, 5s budget per host)
    │              │  Linux: one sh -s script reading /proc, df, systemctl
    │              │  Windows: one PowerShell script returning JSON
    ▼              ▼
            parser per OS  ← raw text / JSON, parsed on the platform side
                   │
                   ▼
              grade ──► SQLite ──► web UI / Markdown / HTML
                   │
                   └──────► alert state machine ──► webhook / SMTP
```

Four rules the code sticks to:

1. **One connection per host.** All collection items run inside a single SSH session. The remote script is rendered from the task's item whitelist, not a fixed shell script.
2. **The remote side reads only.** No custom commands, no remote parsing, no writes.
3. **A parse failure is not a zero.** Failed samples are stored as `bad_data` and surface in the report as `failed_as` (critical by default), never as "healthy".
4. **Credentials never touch the database.** Keys are referenced by path, passwords by `*_env` environment variables.

## Quick start

Building from source needs Go 1.26+. The resulting binary is static (`CGO_ENABLED=0`) and has no runtime dependencies.

### Prebuilt binaries

Archives for Linux, macOS and Windows on amd64 and arm64 are attached to [Releases](https://github.com/AiLunSin/server-inspection/releases). Unpack and run `sip` (`sip.exe` on Windows).

### Demo, no hosts required

```bash
cd sip
go build -o sip ./cmd/sip
./sip --demo
```

`--demo` prints the listen address and credentials. Open <http://127.0.0.1:8080> and log in as `admin` / `demo`. The seed data contains two hosts, three runs and three alerts in different states. Use `--listen 127.0.0.1:9000` to change the port, or `SIP_DEMO_PASSWORD` to change the password. On Windows, run `.\sip.exe --demo`.

### Real hosts

Copy the example config, edit `hosts` and `tasks`, export the password variables, then start:

```bash
cd sip
cp examples/config.yaml config.yaml
export WIN_DB01_PASS='...'
export SIP_ADMIN_PASSWORD='...'    # optional; generated and printed on first start otherwise
go run ./cmd/sip --config config.yaml
```

On first start the SQLite file is created at `storage.path`. If `SIP_ADMIN_PASSWORD` is unset, a random admin password is printed to stdout once.

A minimal config looks like this:

```yaml
server:
  listen: ":8080"

storage:
  path: "./data/sip.db"
  retention: { detail_days: 30, rollup_days: 365 }

collect:
  concurrency: 10
  connect_timeout: 3s
  command_timeout: 4s
  host_budget: 5s

items: [cpu.usage, mem.usage, disk.usage, proc.count, service.state]

hosts:
  - name: web-01
    address: 10.0.0.11
    os_family: linux
    auth: { type: key, user: sip, key_path: "~/.ssh/id_ed25519" }
    disks: ["/", "/data"]
    services: ["nginx", "sshd"]

  - name: win-db-01
    address: 10.0.0.21
    os_family: windows
    auth: { type: password, user: "sip", password_env: "WIN_DB01_PASS" }
    disks: ["C:", "D:"]
    services: ["MSSQLSERVER"]

tasks:
  - id: daily-core
    name: core hosts, daily
    cron: "0 2 * * *"
    timezone: Asia/Shanghai
    items: [cpu.usage, mem.usage, disk.usage, proc.count, service.state]
    targets: [web-01, win-db-01]
    failed_as: critical
    thresholds:
      cpu.usage:  { warning: 70, critical: 90, for: 3 }
      mem.usage:  { warning: 80, critical: 92, for: 3 }
      disk.usage: { warning: 80, critical: 90, for: 1 }
      service.state: { warning_on: ["inactive", "failed"] }
```

The full schema is in [`sip/examples/config.yaml`](./sip/examples/config.yaml); [`docs/技术方案.md`](./docs/技术方案.md) explains the field choices.

## Configuration

YAML is the only source of truth. The web UI is read-only in this version; config changes take effect after a restart.

| Field | Notes |
|---|---|
| `items` / `tasks[].items` | Item whitelist. A task without `items` inherits the global list |
| `collect.concurrency` | Hosts collected in parallel (default 10) |
| `collect.host_budget` | Total budget per host (default 5s) |
| `collect.retry` | Retries timeouts and unreachable hosts only; auth and permission errors are not retried |
| `storage.retention` | 30 days of detail, 365 days of hourly rollups by default |
| `notify.suppress_window` / `repeat_interval` | Alert suppression window and repeat interval |
| `notify.webhook.secret_env` | HMAC key, sent as `X-Sip-Signature: sha256=...` |
| `notify.smtp` | Implicit TLS on 465/994, STARTTLS on 587 |
| `collect.ssh.known_hosts` | Use an existing `known_hosts`; otherwise a TOFU fingerprint is stored in the database |

Secrets are read from environment variables only. They are not written to the database, logs or reports.

## Alerts

Thresholds live in `tasks[].thresholds`. A numeric item fires when the sample reaches `warning` or `critical`; `service.state` matches against `warning_on`. The `for` field counts consecutive inspections that hit the rule — it is not a time window.

Each alert moves through `pending → firing → acked → resolved`. Suppression windows and repeat intervals keep a failing channel from becoming a notification storm.

Webhook payloads are JSON. When a secret is configured, the signature is HMAC-SHA256 over the raw request body, in the `X-Sip-Signature` header. A 2xx response with a non-zero `errcode` field is treated as a failure, which covers WeCom and DingTalk gateways that report errors inside a 200.

To check a notification channel without starting the server or waiting for an inspection:

```bash
go run ./cmd/sip notify test --config config.yaml
```

This sends one synthetic event and writes nothing to the database.

## HTTP API

All `/api/v1` routes require the session cookie from `POST /login`.

| Route | Purpose |
|---|---|
| `GET /healthz` / `GET /readyz` | Liveness / dependency readiness |
| `GET /api/v1/hosts` | Host list |
| `GET /api/v1/runs` | Recent runs |
| `GET /api/v1/runs/{id}` | Run detail |
| `GET /api/v1/alerts` | Alert list |
| `GET /runs/{id}/export?fmt=md\|html` | Export a report |

The web pages mirror the API: overview, hosts (with a 7-day trend), runs, alerts. A run can be triggered manually with `POST /tasks/{id}/run`.

## Limits

- Single instance, one SQLite file. No multi-writer, no HA.
- `for: N` counts consecutive runs, not minutes.
- Config is file-only; the web UI cannot edit it, and changes apply after a restart.
- Windows targets need OpenSSH Server and PowerShell; a preflight check reports `E_WIN_NO_SSHD` otherwise.
- Collection was verified against Alpine 3.21 + OpenSSH 9.9, Win32-OpenSSH 9.5, QQ Mail over implicit TLS on 465, and a public webhook endpoint. Enterprise mail gateways and authenticated internal endpoints still need a staging check.

## Status

`v0.1.0`. 114 tests across 17 packages; CI runs vet, build and test on pushes to `main` and on pull requests. Linux and Windows parsers, cron and interval scheduling, the alert lifecycle, the four-page read-only web UI, Markdown/HTML export and SQLite storage are in place. Milestones M0–M3 are closed; v0.1.0 ships six platform archives with a checksum file.

The current build is `CGO_ENABLED=0`. Multi-platform archives are defined in [`sip/.goreleaser.yaml`](./sip/.goreleaser.yaml).

## Documentation

| Document | Contents | Language |
|---|---|---|
| [README.zh-CN.md](./README.zh-CN.md) | This page in Chinese | 中文 |
| [quickstart.md](./sip/docs/quickstart.md) | Demo, first real host, verification, troubleshooting | English |
| [quickstart.zh-CN.md](./sip/docs/quickstart.zh-CN.md) | 快速开始 | 中文 |
| [security.md](./sip/docs/security.md) | Credentials, host keys, read-only boundary, hardening | English |
| [security.zh-CN.md](./sip/docs/security.zh-CN.md) | 安全说明 | 中文 |
| [技术方案.md](./docs/技术方案.md) | Design baseline v0.2: ADRs, data model, scheduling, reporting, alerting, web, security, test strategy, milestones | 中文 |
| [spec.md](./.codeartsdoer/specs/server_inspection/spec.md) | Requirements spec v0.1 (EARS acceptance criteria) | 中文 |
| [sip/README.md](./sip/README.md) | Module layout and build notes | English |

## Development

```bash
source scripts/dev-env.sh    # project-local Go + MinGW; no system changes
bash scripts/gate.sh         # gofmt / vet / build / test / CGO_ENABLED=0 / -race
bash scripts/acceptance.sh   # demo end-to-end acceptance, 18 checks
```

On Windows PowerShell, use `. .\scripts\dev-env.ps1` instead of `source` (you may need `Set-ExecutionPolicy -Scope Process -ExecutionPolicy Bypass` first).

The toolchain lives in `.tools/` and is excluded from version control; rebuild instructions are in [`scripts/README.md`](./scripts/README.md).

## License

MIT © 2026 AiLunSin. See [LICENSE](./LICENSE).

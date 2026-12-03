# sip

Go module for the SIP binary. User documentation lives at the repository root:

- [README](../README.md) · [中文说明](../README.zh-CN.md)
- [Quick start](docs/quickstart.md) · [快速开始](docs/quickstart.zh-CN.md)
- [Security](docs/security.md) · [安全说明](docs/security.zh-CN.md)

## Layout

| Path | Responsibility |
|---|---|
| `cmd/sip` | Entry point: flags, demo mode, `notify test`, wiring |
| `internal/collector/ssh` | SSH dialing, host-key policy, script rendering, execution |
| `internal/collector/protocol` | Section framing and Windows JSON decoding |
| `internal/analyze/linux` | `/proc`, `df`, `systemctl` parsers |
| `internal/analyze/windows` | Win32 JSON parsers |
| `internal/engine` | One inspection run: collect, parse, grade, persist |
| `internal/scheduler` | Cron and interval scheduling, retention maintenance |
| `internal/report` | Grading and Markdown / HTML export |
| `internal/alert` | Threshold rules and the alert state machine |
| `internal/notify` | Dispatcher, webhook and SMTP channels |
| `internal/store` | SQLite schema, migrations and repositories |
| `internal/web` | Server-rendered pages and JSON API |
| `examples` | Example config, embedded into the binary |
| `docs` | Quick start and security guides |

## Build

```bash
go build -o sip ./cmd/sip          # release builds set CGO_ENABLED=0 in .goreleaser.yaml
go test ./...                      # 114 tests
```

From the repository root, `scripts/gate.sh` runs the same checks as CI plus a `CGO_ENABLED=0` build and the race detector. `scripts/acceptance.sh` drives the demo end to end.

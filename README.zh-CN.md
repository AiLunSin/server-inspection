# SIP

**只开一个 SSH 只读账号做服务器巡检。目标机不装 agent、不装 exporter，也不需要任何运行时。**

[![ci](https://github.com/AiLunSin/server-inspection/actions/workflows/ci.yml/badge.svg)](https://github.com/AiLunSin/server-inspection/actions/workflows/ci.yml)
[![go](https://img.shields.io/badge/go-1.26%2B-00ADD8.svg)](./sip/go.mod)
[![tests](https://img.shields.io/badge/tests-114-2ea44f.svg)](#开发)
[![license](https://img.shields.io/badge/license-MIT-blue.svg)](./LICENSE)

[English](./README.md) · **简体中文**

SIP 通过 SSH 连上一批 Linux / Windows 机器，把 `/proc`、`df` 和 Win32 API 里的原始计数拉回来，按采集项阈值给每台主机评级，最后生成一份能看、能导出、能告警的报告。交付物是一个 Go 二进制加一个 SQLite 文件，被巡检的机器保持原样。

## 目录

- [为什么做这个](#为什么做这个)
- [适合谁](#适合谁)
- [采集项](#采集项)
- [工作方式](#工作方式)
- [快速开始](#快速开始)
- [配置](#配置)
- [告警](#告警)
- [HTTP 接口](#http-接口)
- [边界](#边界)
- [现状](#现状)
- [文档](#文档)
- [开发](#开发)
- [License](#license)

## 为什么做这个

给几十台机器做体检，通常有三条路，各有各的税：

| 方案 | 代价 |
|---|---|
| 每台装 agent / exporter | 装、升级、开端口，Windows 上尤其麻烦 |
| 搭一套监控平台 | 为了看一眼磁盘余量，先得上 Prometheus + Grafana + 一堆规则 |
| 人工 SSH 上去敲命令 | 不可复现，也没人看第二遍 |

这个项目走第四条：**平台侧持有只读凭据，主动把数据拉回来**。远端只做取数——`cat`、`df`、`ps`、`systemctl` 之类的只读命令，不做解析、不做 awk、不做判断；解析、评级、告警全部在本地完成。这样发行版差异渗不进判定逻辑，目标机也零改动。

输出刻意做成结论而不是大盘：每轮巡检结束时，每台主机有一个健康评级，以及支撑这个评级的采集项明细。

## 适合谁

| 你的情况 | 结论 |
|---|---|
| 几十台以内、能开 SSH、不想在目标机装任何东西 | **适合**，这就是设计目标 |
| 想要一个"及格 / 不及格"的结论，而不是一堆曲线 | **适合**，输出是带评级的报告 |
| 200 台以上，或要求秒级指标 | **不适合**，SSH 握手会吃掉采集预算 |
| 要长期时序存储、大盘、告警规则引擎 | **不是 Prometheus 的替代品** |
| 要远程下发命令、改目标机配置 | **明确不做**，通道能力只有"读" |
| 要 Word / PDF 报告 | 导出 HTML 后用浏览器打印 |

## 采集项

| 采集项 | Linux | Windows | 数据源 |
|---|:---:|:---:|---|
| `cpu.usage` | ✓ | ✓ | 间隔 500ms 的两次 `/proc/stat`；`GetSystemTimes` |
| `cpu.load` | ✓ | | `/proc/loadavg` |
| `mem.usage` | ✓ | ✓ | `/proc/meminfo`；`GlobalMemoryStatusEx` |
| `swap.usage` | ✓ | | `/proc/meminfo` |
| `disk.usage` | ✓ | ✓ | `df -Pk`；`DriveInfo` |
| `disk.inode` | ✓ | | `df -Pki` |
| `disk.io` | ✓ | | 间隔采样的两次 `/proc/diskstats` |
| `proc.count` | ✓ | ✓ | `ps -e`；`Get-Process` |
| `proc.state` | ✓ | | 按配置的进程名 `pgrep -fc` |
| `service.state` | ✓ | ✓ | `systemctl is-active`；`Get-Service` |
| `sys.info` | ✓ | ✓ | `uname -srm`；`Environment.OSVersion` |

Windows 侧返回 JSON，由平台解析。取数改用 Win32/.NET API 而不是 CIM：`sshd` 可能跑在网络登录令牌下，这时 `Get-CimInstance` 会直接拒绝访问。

## 工作方式

```
config.yaml
    │
    ▼
调度器 ──► SSH 连接池（同时 10 台，单机预算 5s）
    │            │  Linux：一段 sh -s 脚本读 /proc、df、systemctl
    │            │  Windows：一段 PowerShell 脚本返回 JSON
    ▼            ▼
        按 OS 选择的解析器  ← 原始文本 / JSON，在平台侧解析
                │
                ▼
           评级 ──► SQLite ──► Web / Markdown / HTML
                │
                └──────► 告警状态机 ──► Webhook / SMTP
```

代码守住的四条规则：

1. **一台主机一个连接。** 所有采集项在同一个 SSH 会话里跑完；远端脚本按任务的采集项白名单渲染，不是一份固定脚本。
2. **远端只读。** 没有自定义命令，不在远端做解析，不写任何文件。
3. **解析失败不填 0。** 失败样本以 `bad_data` 落库，在报告里按 `failed_as` 处理（默认 critical），不把"不知道"伪装成"健康"。
4. **凭据不进库。** 私钥走 `key_path`，口令走 `*_env` 环境变量。

## 快速开始

源码构建需要 Go 1.26+。产物是静态单文件（`CGO_ENABLED=0`），运行时不依赖其他组件。

### 预编译产物

Linux、macOS、Windows 的 amd64 / arm64 归档挂在 [Releases](https://github.com/AiLunSin/server-inspection/releases) 下，解压后直接运行 `sip`（Windows 为 `sip.exe`）。

### 演示模式，不需要真机

```bash
cd sip
go build -o sip ./cmd/sip
./sip --demo
```

`--demo` 会打印实际监听地址和账号密码。浏览器打开 <http://127.0.0.1:8080>，用 `admin` / `demo` 登录。内置数据包含两台主机、三次巡检和三条不同状态的告警。换端口用 `--listen 127.0.0.1:9000`，换口令用 `SIP_DEMO_PASSWORD`。Windows 下运行 `.\sip.exe --demo`。

### 接入真实主机

复制示例配置，改 `hosts` 和 `tasks`，注入口令环境变量后启动：

```bash
cd sip
cp examples/config.yaml config.yaml
export WIN_DB01_PASS='...'
export SIP_ADMIN_PASSWORD='...'    # 可选；不设置则首次启动生成并打印
go run ./cmd/sip --config config.yaml
```

首次启动会在 `storage.path` 创建 SQLite。若没设 `SIP_ADMIN_PASSWORD`，会随机生成一个管理员口令并打印到 stdout，只打印这一次。

一份最小配置：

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
    name: 核心主机每日巡检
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

完整字段见 [`sip/examples/config.yaml`](./sip/examples/config.yaml)；字段取舍见 [`docs/技术方案.md`](./docs/技术方案.md)。

## 配置

YAML 是唯一配置源。这一版 Web 只读，改配置需重启生效。

| 字段 | 说明 |
|---|---|
| `items` / `tasks[].items` | 采集项白名单。任务不配 `items` 时继承全局 |
| `collect.concurrency` | 并发采集主机数（默认 10） |
| `collect.host_budget` | 单主机总预算（默认 5s） |
| `collect.retry` | 只重试超时 / 不可达；认证与权限错误不重试 |
| `storage.retention` | 默认明细 30 天、小时聚合 365 天 |
| `notify.suppress_window` / `repeat_interval` | 告警抑制窗口与重复提醒间隔 |
| `notify.webhook.secret_env` | HMAC 密钥，签名放在 `X-Sip-Signature: sha256=...` |
| `notify.smtp` | 465/994 隐式 TLS，或 587 STARTTLS |
| `collect.ssh.known_hosts` | 用现有 `known_hosts`；不配置则把首次指纹以 TOFU 方式落库复用 |

敏感值只从环境变量读取，不写入数据库、日志或报告。

## 告警

规则写在 `tasks[].thresholds`。数值项达到 `warning` / `critical` 即命中；`service.state` 按 `warning_on` 匹配。`for` 表示"连续 N 次巡检命中"，不是时间窗口。

每条告警按 `pending → firing → acked → resolved` 流转。抑制窗口和重复提醒间隔用于避免渠道故障时刷屏。

Webhook 推送 JSON；配置密钥后对原始请求体做 HMAC-SHA256，放在 `X-Sip-Signature` 头里。HTTP 200 但响应体 `errcode` 非 0 也按失败处理，兼容企业微信、钉钉这类把错误藏在 200 里的网关。

不启动服务、不等巡检，只验证通知渠道：

```bash
go run ./cmd/sip notify test --config config.yaml
```

它只发一条合成事件，不写数据库。

## HTTP 接口

`/api/v1` 下的路由都需要 `POST /login` 拿到的会话 Cookie。

| 路径 | 用途 |
|---|---|
| `GET /healthz` / `GET /readyz` | 存活 / 依赖就绪 |
| `GET /api/v1/hosts` | 主机列表 |
| `GET /api/v1/runs` | 最近报告 |
| `GET /api/v1/runs/{id}` | 报告详情 |
| `GET /api/v1/alerts` | 告警列表 |
| `GET /runs/{id}/export?fmt=md\|html` | 导出报告 |

Web 页面与接口对应：总览、主机（含 7 天趋势）、报告、告警。没到周期时可以 `POST /tasks/{id}/run` 手动触发一次巡检。

## 边界

- 单实例、单 SQLite 文件，不做多写和 HA。
- `for: N` 是连续 N 次巡检，不是 N 分钟。
- 配置只认文件；Web 不能改配置，改动重启生效。
- Windows 目标机需要启用 OpenSSH Server 与 PowerShell，否则预检直接报 `E_WIN_NO_SSHD`。
- 采集已在 Alpine 3.21 + OpenSSH 9.9、Win32-OpenSSH 9.5、QQ 邮箱 465 隐式 TLS 和公网 Webhook 端点上验证过。企业邮箱网关和带鉴权的内网端点仍需在现场联调。

## 现状

`v0.1.0`。17 个包 114 个测试，CI 在 `main` 的 push 和 pull request 上跑 vet / build / test。Linux 与 Windows 两套解析器、cron 与固定间隔调度、告警闭环、四页只读 Web、Markdown / HTML 导出、SQLite 存储均已就位。M0–M3 已完成；v0.1.0 提供 6 个平台归档和校验文件。

当前产物 `CGO_ENABLED=0`。多平台归档定义见 [`sip/.goreleaser.yaml`](./sip/.goreleaser.yaml)。

开发机上的实测记录：

- Linux 采集：QEMU 里的 Alpine 3.21 + OpenSSH 9.9，走真实 TCP/SSH，覆盖 CPU、内存、磁盘、进程数、服务状态；主机密钥 TOFU 落库，第二次巡检不再重新信任。
- Windows 采集：真实 Win32-OpenSSH 9.5，CPU / 内存 / 磁盘 / 进程数 / 服务状态五项全部 `ok`；`Winmgmt` 因权限显式标为 `AccessDenied`，不误报也不告警。
- 告警链路：阈值命中 → Webhook（独立实现复算签名一致）→ SMTP（本地收信端与 QQ 邮箱收件箱均收到，主题正文完整）。
- 压测：100 台伪 SSH 主机负载测试、30 台主机单轮巡检，重试与超时隔离由测试覆盖。

## 文档

| 文档 | 内容 | 语言 |
|---|---|---|
| [README.md](./README.md) | 本页英文版 | English |
| [quickstart.md](./sip/docs/quickstart.md) | 演示、接入首台真机、验证与排错 | English |
| [quickstart.zh-CN.md](./sip/docs/quickstart.zh-CN.md) | 快速开始 | 中文 |
| [security.md](./sip/docs/security.md) | 凭据、Host Key、只读边界与加固 | English |
| [security.zh-CN.md](./sip/docs/security.zh-CN.md) | 安全说明 | 中文 |
| [技术方案.md](./docs/技术方案.md) | 设计基线 v0.2：ADR、数据模型、调度、报告、告警、Web、安全、测试策略、里程碑 | 中文 |
| [spec.md](./.codeartsdoer/specs/server_inspection/spec.md) | 需求规格 v0.1（EARS 验收条件） | 中文 |
| [sip/README.md](./sip/README.md) | 模块划分与构建说明 | English |

## 开发

```bash
source scripts/dev-env.sh    # 项目内 Go + MinGW，不改系统环境
bash scripts/gate.sh         # gofmt / vet / build / test / CGO_ENABLED=0 / -race
bash scripts/acceptance.sh   # demo 端到端验收，18 项检查
```

Windows PowerShell 用 `. .\scripts\dev-env.ps1`，首次可能要先执行
`Set-ExecutionPolicy -Scope Process -ExecutionPolicy Bypass`。

工具链放在 `.tools/`，不进版本库；重装方式见 [`scripts/README.md`](./scripts/README.md)。

## License

MIT © 2026 AiLunSin，见 [LICENSE](./LICENSE)。

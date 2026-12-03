# SIP · Server Inspection Platform

SIP is a single-binary, self-hosted **server inspection** tool: it collects CPU / memory /
disk / load / process / service state over SSH, runs scheduled inspections, renders reports
in a web UI, and sends alerts to Webhook or SMTP.

It is designed for a single operator or a small team: no external database, no agent on the
target hosts, and no Node.js build chain.

---

## 中文说明

### 它能做什么

- **只读采集**：通过 SSH 拉取 CPU、内存、磁盘、负载、进程数、服务状态（Linux）；Windows 通过 OpenSSH + PowerShell 输出 JSON。
- **定时巡检**：支持 cron（5 段）与固定间隔；间隔调度基于计划时间链，不随执行耗时漂移。
- **报告与可视化**：总览、主机详情与 7 天趋势、历史报告、报告导出（Markdown / HTML）。
- **告警闭环**：阈值 / 服务状态规则 → `pending → firing → acked → resolved`，支持抑制窗口、重复提醒、Webhook（HMAC 签名）与 SMTP。
- **可恢复**：重启后报告、告警、会话不丢失；遗留 `running` 运行会标记为 `interrupted`。

### 不做什么

不做日志检索、APM、容器编排、CMDB，也不执行远程修复命令。它只负责“巡检（观测 + 报告 + 告警）”。

### 快速开始（无需真实主机）

```bash
cd sip
go run ./cmd/sip --demo
# 或使用预编译： ./dist/sip --demo   （Windows: dist\sip.exe --demo）
```

打开 <http://127.0.0.1:8080>，默认账号 `admin` / `demo`（可用 `SIP_DEMO_PASSWORD` 覆盖）。
演示模式使用当前目录下的临时 SQLite：正常退出时清理，异常终止的残留目录会在下次启动时清理。

### 接入真实主机

```bash
cp examples/config.yaml config.yaml
# 编辑 hosts / auth / tasks，然后：
export WIN_DB01_PASS='...'        # 口令登录必须走环境变量
export SIP_ADMIN_PASSWORD='...'   # 首次启动的管理员口令；不设置则随机生成并打印
go run ./cmd/sip --config config.yaml

# 只发一条测试通知，验证通知渠道配置（不启动服务、不跑巡检）
go run ./cmd/sip notify test --config config.yaml
```

Linux 主机推荐使用专用只读账号 + 私钥（`key_path`，文件权限 `0600`）。Windows 需要启用
OpenSSH Server 与 PowerShell。

### 配置要点

| 配置 | 说明 |
|---|---|
| `items` / `task.items` | 采集项白名单；任务未配置时使用全局默认 |
| `collect.concurrency` | 并发采集主机数（默认 10） |
| `collect.host_budget` | 单主机总预算（默认 5s） |
| `collect.retry` | 仅对超时/不可达重试，认证/权限错误不重试 |
| `storage.retention` | 明细保留 30 天、小时聚合保留 365 天 |
| `notify.suppress_window` / `repeat_interval` | 告警抑制窗口与重复提醒间隔 |
| `notify.webhook.secret_env` | Webhook HMAC 密钥（`X-Sip-Signature: sha256=...`）；HTTP 200 但响应体 `errcode`≠0 也视为失败 |
| `notify.smtp` | 465/994 implicit TLS 或 587 STARTTLS |

敏感值只从环境变量读取，不写入数据库、日志或报告。

### HTTP 接口

| 路径 | 说明 |
|---|---|
| `GET /healthz` / `GET /readyz` | 存活 / 依赖就绪 |
| `GET /api/v1/hosts` | 主机列表（需登录） |
| `GET /api/v1/runs` | 最近报告列表 |
| `GET /api/v1/runs/{id}` | 报告详情 |
| `GET /api/v1/alerts` | 告警列表 |
| `GET /runs/{id}/export?fmt=md\|html` | 导出报告 |

### 开发与验证

```bash
source ../scripts/dev-env.sh    # Go + gcc（-race 需要 cgo）
bash ../scripts/gate.sh         # gofmt / vet / build / test / CGO0 / -race
bash ../scripts/acceptance.sh   # demo 端到端验收（18 项检查）
goreleaser release --snapshot --clean   # 6 平台归档 + checksums.txt（发布产物）
```

`go test ./... -race` 覆盖采集协议、Linux/Windows 解析、并发与重试、告警状态机、
调度器、Web 与导出、告警→Webhook 全链路，以及 100 台伪 SSH 压测与 v1→latest 升级。

### 已知边界

- 单实例、SQLite；适合个人/小团队，不面向超大规模。
- 告警 `for` 表示“连续 N 次巡检命中”，不是时间窗口。
- 服务端不生成 PDF；HTML 导出可用浏览器打印为 PDF。
- Windows 采集需要目标机启用 OpenSSH Server 与 PowerShell。
- 真实 Linux 采集、告警 → Webhook（HMAC 验签）→ SMTP（465 implicit TLS）已在开发机联调通过：
  目标机为 QEMU 中的 Alpine 3.21 + OpenSSH 9.9，邮件由本地 TLS SMTP 收信端接收。
- 真实公网链路另测过：QQ 邮箱（个人版）`smtp.qq.com:465` 投递到收件箱；Webhook 推送至
  `webhook.site` 公网端点，签名用独立实现复算一致。企业邮箱与带鉴权的内网网关仍需现场联调。
- 真实 Windows 采集分两条链路实测过（本机 Windows 11 + Win32-OpenSSH 9.5）：
  - 本地/批处理登录上下文（临时 paramiko SSH 服务端）：5 项全部 `ok`。
  - Win32-OpenSSH（修复前）：sshd 使用“网络登录”令牌（`NT AUTHORITY\NETWORK`），
    `Get-CimInstance` 返回 `0x80041003`（拒绝访问），导致 `cpu/mem/disk` 采集成 `bad_data`；
    `proc.count` 正常，`Get-Service` 对 `Spooler` 正常、对 `Winmgmt` 返回 `NotFound`。
- Windows 采集已切换为 Win32/.NET API（`GetSystemTimes`、`GlobalMemoryStatusEx`、`DriveInfo`），不再依赖 CIM；
  `service.state` 区分 `NotFound` 与 `AccessDenied`。
  已在真实 Win32-OpenSSH 9.5 上端到端验证：5 项全部 `ok`，`Winmgmt` 为 `AccessDenied` 且不告警，
  `bad_data` 告警通知带 `sample_status` 且不含 `value`。
- Windows 脚本经 stdin 传入 PowerShell（`-Command -`）：sshd 经 cmd 执行，命令行上限 8191，
  `-EncodedCommand` 的 base64 会超限；脚本模板保持纯 ASCII，避免 PowerShell 5.1 按 ANSI 解码非 ASCII 注释。
- `scripts/acceptance.sh` 是演示模式验收；真实主机侧建议先在测试环境跑一轮。

### License

MIT，见 [LICENSE](LICENSE)。欢迎 Issue / PR。
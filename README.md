# server-inspection · 服务器巡检平台

[![ci](https://github.com/AiLunSin/server-inspection/actions/workflows/ci.yml/badge.svg)](https://github.com/AiLunSin/server-inspection/actions/workflows/ci.yml)
[![go](https://img.shields.io/badge/go-1.26%2B-00ADD8.svg)](./sip/go.mod)
[![tests](https://img.shields.io/badge/tests-114-2ea44f.svg)](README.md#开发)
[![license](https://img.shields.io/badge/license-MIT-blue.svg)](./LICENSE)

> **不装 agent、只开一个 SSH 只读账号：把一批 Linux / Windows 机器的 CPU、内存、磁盘、进程拉回来算一遍，出一份带评级的报告，异常走 Webhook / 邮件。**
>
> *Agentless server inspection over read-only SSH: pull `/proc` and WMI, grade the result, alert on regressions. One Go binary, no runtime to install.*

**现状**：`v0.1.0`，单二进制（`CGO_ENABLED=0`）。17 个包的 **114 个测试全过**；Linux 与 Windows 两套解析器；cron / 固定间隔巡检；告警 `pending → firing → acked → resolved` 闭环（Webhook HMAC 签名 + SMTP）；Web 四页（总览 / 主机 / 运行 / 告警）一期只读；报告可导出 Markdown / HTML；SQLite 单文件存储。设计基线是 [`docs/技术方案.md`](./docs/技术方案.md) v0.2，M0–M2 已落地，M3 还差发布产物（尚未发 release）。

---

## 它解决什么

给几十台机器做「体检」，通常有三条路，各有各的税：

| 方案 | 代价 |
|---|---|
| 装 agent / exporter | 每台都要装、要升级、要开端口；Windows 上尤其麻烦 |
| 现成的监控平台 | 为了看一眼磁盘余量，先得搭 Prometheus + Grafana + 一堆规则 |
| 人工 SSH 上去敲命令 | 不可复现，也没人看第二遍 |

这个项目走第四条：**平台侧持有只读凭据，主动把数据拉回来**。远端只做一件事——`cat /proc/*` 和 `df`，不做判断、不做 awk；所有解析、评级、告警都在本地完成。目标机零改动，双击就能跑。

## 该不该用

| 你的情况 | 结论 |
|---|---|
| 几十台以内、能开 SSH、不想在目标机装任何东西 | **适合**。这是设计目标 |
| 需要一个「及格 / 不及格」的结论，而不是一堆曲线 | **适合**。输出是带评级的报告 |
| 200 台以上，或要求秒级指标 | **不适合**。SSH 握手成本会吃掉采集预算（技术方案 §1.6 写了复审触发条件） |
| 要长期时序存储、大盘、告警规则引擎 | **不是 Prometheus 的替代品**。这里只做周期性体检 |
| 要远程下发命令、改目标机配置 | **明确不做**。通道能力被压缩到「读」 |
| 要 Word / PDF 报告 | **不做内嵌**。用浏览器打印成 PDF；理由见 ADR-006 |
| 目标机是 Windows 但没开 OpenSSH Server | **先启用**，否则整机采集失败（有预检和明确错误码） |

## 安装

需要 Go 1.26+（见 `sip/go.mod`）：

```bash
cd sip
go build -o sip ./cmd/sip
```

`CGO_ENABLED=0` 下是纯静态单文件，拷到目标平台即可运行。多平台产物由 `sip/.goreleaser.yaml` 定义（尚未发布 release）。

## 快速开始

先不接真机，用内置示例数据看一眼长什么样：

```bash
cd sip
go build -o sip ./cmd/sip
./sip --demo
# 浏览器打开 http://127.0.0.1:8080   账号 admin / 密码 demo
```

`--demo` 会打印实际监听地址和账号；换端口用 `--listen 127.0.0.1:9000`。

接真机：把下面的配置存成 `config.yaml`，然后 `./sip --config config.yaml`。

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

items: [cpu.usage, mem.usage, disk.usage, disk.io, proc.count]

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
```

首次启动若用户表为空，会生成随机密码并打印到 stdout。完整字段见技术方案 §附录。

## 采集与判定

- **一个连接跑完**：单连接内用 `sh -s` 依次执行所有采集项，把 RTT 压到 1 次；并发池默认 10。
- **远端正只取数**：`cat /proc/stat`、`/proc/meminfo`、`df`、WMI 查询，不做判断，避免发行版差异渗进判定逻辑。
- **凭据不进库**：私钥走 `key_path`，密码走 `*_env` 环境变量；Host Key 默认 `strict`（`known_hosts` 或库内 TOFU 指纹），不允许默认 `insecure`。
- **失败不填 0**：解析失败标 `bad_data` 并进报告，不把「不知道」伪装成「健康」。
- **配置单一来源**：YAML 是唯一配置源，Web 一期只读，改配置重启生效（ADR-003）。

## 它不做什么

- 不做远程命令下发，通道能力只有「读」。
- 不做 agent 通道（二期可加：实现同一个 `Collector` 接口，上层零改动）。
- 不做 PDF 内嵌、不做多租户、不做云端同步。
- 不做任意自定义采集命令（明确拒绝，避免把只读通道变成半台跳板机）。

## 文档

| 文档 | 内容 |
|---|---|
| [`sip/README.md`](./sip/README.md) | 功能全表与用法（中英双语）：采集项、调度、报告、告警、可恢复性 |
| [`sip/docs/quickstart.md`](./sip/docs/quickstart.md) | 从零到第一份报告的逐步操作 |
| [`sip/docs/security.md`](./sip/docs/security.md) | 凭据、Host Key、只读边界与加固建议 |
| [`docs/技术方案.md`](./docs/技术方案.md) | 设计基线 v0.2：ADR-001…006、采集层、数据模型、调度、报告、告警、Web、安全、测试策略、里程碑、风险 |
| [`.codeartsdoer/specs/server_inspection/spec.md`](./.codeartsdoer/specs/server_inspection/spec.md) | 需求规格 v0.1（EARS 验收条件） |
| [`sip/.goreleaser.yaml`](./sip/.goreleaser.yaml) | 多平台构建与打包定义 |

## 开发

```bash
source scripts/dev-env.sh    # 项目内便携 Go 1.27 + MinGW（不改系统环境）
cd sip
go build ./...
go test ./...                # 17 个包 / 114 个测试
```

工具链不进版本库（`.tools/` 已在 `.gitignore` 排除），重装方式见 [`scripts/README.md`](./scripts/README.md)。

## License

MIT。见 [LICENSE](./LICENSE)。

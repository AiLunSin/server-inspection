# 快速开始

[English](./quickstart.md) · **简体中文**

以下步骤假设当前目录是 `sip/`。返回 [README](../../README.zh-CN.md)。

## 1. 运行演示（5 分钟内看到结果）

```bash
go run ./cmd/sip --demo
```

预期输出：

```text
初始管理员账号: admin
初始密码: demo
SIP 演示模式已启动: http://127.0.0.1:8080
```

浏览器打开 <http://127.0.0.1:8080>，用 `admin` / `demo` 登录。演示数据包含两台主机、三次巡检和三条不同状态的告警。

可用 `SIP_DEMO_PASSWORD` 覆盖演示口令。

## 2. 接入真实主机

```bash
cp examples/config.yaml config.yaml
```

至少修改 `hosts` 的 `address` / `auth`，以及 `tasks[].targets`。口令登录必须用环境变量：

```bash
export WIN_DB01_PASS='your-password'
export SIP_ADMIN_PASSWORD='choose-a-strong-password'
```

Windows PowerShell 下用 `$env:WIN_DB01_PASS="your-password"` 代替 `export`；变量只在当前窗口生效。

启动：

```bash
go run ./cmd/sip --config config.yaml
```

首次启动会在 `storage.path`（默认 `./data/sip.db`）创建 SQLite。

## 3. 验证

```bash
curl -s http://127.0.0.1:8080/healthz        # ok
curl -s http://127.0.0.1:8080/readyz         # ready
```

通知渠道可以单独验证，不必启动服务或等待巡检：

```bash
go run ./cmd/sip notify test --config config.yaml
```

预期每个渠道输出一行 `[ OK ] webhook (8ms)` / `[ OK ] smtp (1203ms)`；任一路失败会打印原因并以退出码 1 结束。失败原因也会写入告警的 `notify_error`（仅落库，页面不展示）。该命令只发一条合成通知（`event=test`），不写数据库、不触发巡检。

登录后可访问：

- `/` 总览（健康 / 警告 / 严重主机数）
- `/hosts` 主机列表；点击名称进入主机详情与 7 天趋势
- `/runs` 历史报告；详情页可导出 Markdown / HTML
- `/alerts` 告警与确认

## 4. 触发一次巡检

任务没到周期时，可在报告中通过 `POST /tasks/{id}/run` 触发；也可以等 cron / interval 到点。调度器会把 trigger / missed / overlap_skip / error 写入审计日志。

## 5. 常见问题

| 现象 | 处理 |
|---|---|
| 启动报 `E_CONFIG_MISSING` | 确认 `--config` 路径存在 |
| 启动报 `E_CONFIG_INVALID_VALUE` | 按提示修正字段；`disks` 支持 `/` 与 `C:` |
| 主机报 `E_AUTH` | 检查私钥权限 / 用户名；口令必须由 `*_env` 注入 |
| 主机报 `E_HOSTKEY_MISMATCH` | Host Key 变化，确认是否重装或中间人；更新 `known_hosts` |
| Windows 报 `E_WIN_NO_SSHD` | 目标机启用 OpenSSH Server 与 PowerShell |
| 告警不推送 | 检查 `notify` 配置；`alerts.notify_error` 会记录失败原因 |
| 端口占用 `E_PORT_IN_USE` | 用 `--listen :其他端口` 或修改 `server.listen` |

## 6. 数据与保留

- 明细：默认 30 天（`storage.retention.detail_days`）
- 小时聚合：默认 365 天（`storage.retention.rollup_days`）
- 维护任务每分钟检查；整点后聚合上一小时，每天 03:00 后清理过期数据

## 7. 已验证 / 未验证环境

已在开发机联调通过：

- Linux 采集：QEMU 虚拟机中的 Alpine 3.21 + OpenSSH 9.9，走真实 TCP/SSH，覆盖 `cpu.usage`、`mem.usage`、`disk.usage`、`proc.count`、`service.state`；主机密钥为 TOFU 并落库复用，第二次巡检不再重新信任。
- Windows 采集（真实 Win32-OpenSSH 9.5 + 网络登录令牌）：CPU 用 `GetSystemTimes`、内存用 `GlobalMemoryStatusEx`、磁盘用 `DriveInfo`，5 个采集项全部 `ok`；`Winmgmt` 因权限显式标为 `AccessDenied`（不再误报 `NotFound`，默认规则不告警），`Spooler` 为 `Running`。
- 实现约束（已在真实 sshd 上踩到）：
  - 脚本经 stdin（`powershell -Command -`）传入，避免 cmd 8191 字符的命令行上限；
  - 脚本模板保持纯 ASCII：PowerShell 5.1 按 ANSI 解码非 ASCII 注释时，行尾可能被解成续行符，把下一条语句并入注释（表现为服务项静默缺失）。
- 告警链路：阈值命中 → Webhook（`X-Sip-Signature` HMAC-SHA256 验签通过）→ SMTP（465 隐式 TLS，本地收信端收到邮件）。
- 真实 SMTP 投递（2026-12-04）：QQ 邮箱（个人版）`smtp.qq.com:465` 隐式 TLS + 授权码，用 `sip notify test` 发送成功（1.46s），收件方确认邮件到达，主题与正文完整、无乱码。
- 真实公网 Webhook 网关（2026-12-04）：`webhook.site` 临时端点收到 HTTP/2 POST（265 字节 JSON），带 `X-Sip-Event: test` 与 `X-Sip-Signature: sha256=...`；用独立实现（PowerShell `HMACSHA256`）对原始 body 重算签名，结果一致。
- 采集失败隔离、重试与超时由 `scripts/gate.sh` 的单元 / 集成测试覆盖。

仍未在开发机验证，需要自备环境：

- 企业邮箱（如 `smtp.exmail.qq.com`）：域策略、发件人一致性校验、IP 白名单需现场确认。本次用 QQ 邮箱个人版覆盖的是"真实公网 SMTP + 授权码 + 465 隐式 TLS"链路。
- 需要自定义鉴权的内部网关（token header、来源 IP 白名单）：本次公网端点未启用鉴权。

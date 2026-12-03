# 安全说明

[English](./security.md) · **简体中文**

SIP 的定位是"只读巡检"，但安全性取决于部署方式。请按以下基线配置。返回 [README](../../README.zh-CN.md)。

## 1. 账号与凭据

- **专用只读账号**：不要用 `root` / 管理员账号做日常巡检。
- **私钥优先**：Linux 使用 `key_path` 引用私钥，文件权限设为 `0600`。
- **口令只走环境变量**：`auth.password_env` 指向的环境变量，平台只在内存中短时持有。
- **凭据不落库**：数据库不保存 SSH 口令 / 私钥；日志、报告、告警均不含明文凭据。
- **Webhook / SMTP 密钥**：同样通过 `secret_env` / `password_env` 注入。

## 2. SSH 通道

- 平台只执行内置采集脚本（Linux `sh -s` 读 `/proc`、`df`、`ps`、`systemctl`；Windows PowerShell 只读系统信息）。
- **禁止自定义命令**：平台不提供"执行任意命令"入口。
- **Host Key**：优先配置 `collect.ssh.known_hosts`；未配置时使用 TOFU（首次记录指纹，后续不匹配即拒连并记录 `E_HOSTKEY_MISMATCH`）。
- **纵深防御**：建议在目标机侧同时限制账号能力（只读 shell / 最小权限），平台侧的限制不能替代目标机权限模型。

## 3. Web 访问

- 单管理员账号；首次启动生成随机口令（或使用 `SIP_ADMIN_PASSWORD`），请妥善保存。
- 会话 Cookie 为 `HttpOnly` + `SameSite=Lax`；通过 HTTPS 访问时自动加 `Secure`。
- 登录失败限速：每 IP 每分钟 5 次。
- 生产环境建议放在反向代理后并启用 TLS；也可配置 `server.tls.cert/key`。
- 若在反向代理后，设置 `server.trust_proxy: true` 才会采用 `X-Forwarded-For`。

## 4. 审计

以下操作写入 `audit_logs`：登录成功 / 失败 / 限速、手动巡检、告警确认、配置加载，以及调度器的 trigger / missed / overlap_skip / error。

## 5. 数据

- SQLite 单实例，建议放在受控目录并限制文件权限。
- 删除主机或调整任务目标后，启动时会将该任务下已移除主机的活跃告警标记为 `resolved`。
- 告警抑制窗口与重复提醒间隔可配置，避免渠道故障时的通知风暴。

## 6. 已知限制

- 真实 SMTP 与真实 Windows 主机已在开发机验证（QQ 邮箱个人版、Win32-OpenSSH 9.5）；企业邮箱与带鉴权的内网网关仍需在目标环境联调。
- `for` 为"连续 N 次巡检命中"，不是时间窗口。
- 单实例部署，不支持多副本同时写同一个 SQLite。

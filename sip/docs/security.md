# Security

**English** · [简体中文](./security.zh-CN.md)

SIP is built as a read-only inspection tool, but how much that helps depends on deployment. The baseline below is the minimum. Back to the [README](../../README.md).

## 1. Accounts and credentials

- **Use a dedicated read-only account.** Do not inspect with `root` or a domain administrator.
- **Prefer keys.** On Linux, point `key_path` at a dedicated key with mode `0600`.
- **Passwords come from the environment.** The value behind `auth.password_env` is held in memory only, for as long as it is needed.
- **Credentials are not stored.** The database holds no SSH passwords or private keys, and logs, reports and alerts contain no plaintext secrets.
- **Webhook and SMTP secrets** are injected the same way, through `secret_env` and `password_env`.

## 2. SSH channel

- The platform only runs its built-in collection scripts: Linux reads `/proc`, `df`, `ps` and `systemctl` through `sh -s`; Windows PowerShell reads system information.
- **No custom commands.** There is no entry point for running arbitrary commands.
- **Host keys.** Configure `collect.ssh.known_hosts` where possible. Without it, the first fingerprint is trusted and stored (TOFU); a later mismatch rejects the connection and records `E_HOSTKEY_MISMATCH`.
- **Defense in depth.** Restrict the account on the target as well (read-only shell, least privilege). Platform-side limits do not replace the target's permission model.

## 3. Web access

- One administrator account. A random password is generated on first start unless `SIP_ADMIN_PASSWORD` is set. Store it safely.
- Session cookies are `HttpOnly` and `SameSite=Lax`, and gain `Secure` when served over HTTPS.
- Failed logins are limited to 5 per IP per minute.
- Put the service behind a reverse proxy with TLS in production, or configure `server.tls.cert` / `server.tls.key`.
- Behind a proxy, set `server.trust_proxy: true` before `X-Forwarded-For` is used.

## 4. Audit

The following are written to `audit_logs`: successful, failed and rate-limited logins, manual runs, alert acknowledgements, config loads, and scheduler events (trigger, missed, overlap_skip, error).

## 5. Data

- SQLite runs as a single instance. Keep the file in a controlled directory with restricted permissions.
- When a host is removed, or a task's targets change, active alerts for removed hosts are marked `resolved` on the next start.
- Suppression windows and repeat intervals are configurable, so a broken channel does not turn into a notification storm.

## 6. Known limitations

- Real SMTP and real Windows hosts were verified on a development machine (QQ Mail personal account, Win32-OpenSSH 9.5). Enterprise mail gateways and authenticated internal endpoints still need to be checked on site.
- `for` means "N consecutive inspections", not a time window.
- Single instance only; multiple replicas must not write to the same SQLite file.

# scripts/ 开发环境

工具链全部放在仓库根的 `.tools/`（不进版本库），不装系统环境、不改系统 PATH。

```
.tools/
  go/bin/go.exe          Go 1.27.4（go.mod 要求 go 1.26.0，故必须 ≥1.26）
  mingw64/bin/gcc.exe    MinGW-w64 gcc 16.2.0（msys2 ucrt64 构建），供 cgo / -race
```

## 用法

```bash
source scripts/dev-env.sh      # bash（Git Bash / Linux / macOS）
. .\scripts\dev-env.ps1        # PowerShell
bash scripts/gate.sh           # 本地门禁 = CI 门禁
bash scripts/gate.sh fast      # 跳过 -race 与 CGO_ENABLED=0 构建
bash scripts/acceptance.sh     # demo 端到端验收（T40，18 项检查）
```

> Windows PowerShell 默认执行策略会拦截 `.ps1`。首次使用时先执行
> `Set-ExecutionPolicy -Scope Process -ExecutionPolicy Bypass`（仅当前进程生效）。
> `dev-env.ps1` 保存为带 UTF-8 BOM，否则 PowerShell 5.1 会把中文注释按 ANSI 读坏。

`dev-env.sh` 会设置：

| 变量 | 值 | 原因 |
|---|---|---|
| `PATH` | `.tools/go/bin`、`.tools/mingw64/bin` 置前 | 用项目内工具链 |
| `CGO_ENABLED` | `1` | `-race` 必须 cgo |
| `CC` | `gcc` | cgo 编译器 |
| `CGO_CFLAGS` / `CGO_LDFLAGS` | `--sysroot=<.tools/mingw64>` | 见下 |
| `GOTOOLCHAIN` | `local` | 禁止 go 自动联网下载工具链 |
| `GOCACHE` / `GOTMPDIR` / `TMP` / `TEMP` | 项目内 `.gocache` / `.tmpgo` | 规避 Windows `%TEMP%` 与 go-build 缓存的 `Access is denied` |

### 为什么需要 `--sysroot`

这套 gcc 是 msys2 的 ucrt64 构建，编译期 sysroot 硬编码为 `/ucrt64`。搬到
`.tools/mingw64` 后 `gcc -print-sysroot` 仍返回 `/ucrt64`，于是找不到
`stddef.h` / `stdio.h` / crt 对象，报 `fatal error: stddef.h: No such file or directory`。
显式传 `--sysroot` 指回本地目录即可；**不要**去系统盘建 `C:\ucrt64` 绕开。`dev-env.sh` 与
`dev-env.ps1` 都已设置 `CGO_CFLAGS` / `CGO_LDFLAGS`。

## 重建 MinGW-w64（约 90MB，清华源 1–2 分钟）

GitHub 直连约 100KB/s，winlibs 233MB 的包要下 40 分钟，且国内加速代理基本失效，
因此改用清华 msys2 镜像的 ucrt64 包按依赖闭包安装：

```bash
B=https://mirrors.tuna.tsinghua.edu.cn/msys2/mingw/ucrt64
# 依赖闭包（2026-12 实测可用；gcc 16 的运行时包已由 gcc-libs 改名为 cc-libs，且为空壳）
PKGS="gcc-16.2.0-7 binutils-2.47-5 crt-14.0.0.r770.g7e515116e-1 headers-14.0.0.r770.g7e515116e-1 \
libwinpthread-14.0.0.r770.g7e515116e-1 windows-default-manifest-20260815-1 \
winpthreads-14.0.0.r770.g7e515116e-1 isl-0.28-1 gmp-6.3.0-2 mpfr-4.2.2-3 mpc-1.4.1-1 \
zlib-1.4-2 zstd-1.6.0-1 libiconv-1.19.1-1 gettext-runtime-1.0-1"
mkdir -p .tools/pkgs && cd .tools/pkgs
for p in $PKGS; do curl -sLO "$B/mingw-w64-ucrt-x86_64-$p-any.pkg.tar.zst"; done
# gcc 16 的 libgcc_s_seh-1.dll / libstdc++-6.dll 只存在于旧版 gcc-libs 里，补一个
curl -sLO "$B/mingw-w64-ucrt-x86_64-gcc-libs-15.2.0-10-any.pkg.tar.zst"
```

解包（Windows 自带 bsdtar 支持 zstd）：

```bash
cd .tools && mkdir -p x
for f in pkgs/*.pkg.tar.zst; do /c/Windows/System32/tar.exe -xf "$f" -C x; done
mv x/ucrt64 mingw64 && rm -rf x pkgs
```

验收：

```bash
source ../scripts/dev-env.sh
gcc --version          # 16.2.0
gcc --sysroot=$(cygpath -m "$PWD/mingw64") t.c -o t.exe   # 能编译并运行
```

## 已知限制

- **本机没有 OpenSSH Server**：`Get-WindowsCapability -Online` 需要管理员权限，
  所以"真实 SSH 主机"无法在本机验证；只能靠伪 SSH 服务（T36）+ 外部主机。
- **`-race` 仅本机可跑**：Linux CI 上直接用发行版 gcc 即可，不需要 `.tools/mingw64`；
  `scripts/gate.sh` 会自动检测 gcc 是否存在。
- `.tools/` 约 1.1GB（Go 800MB + gcc 300MB），不纳入版本库。

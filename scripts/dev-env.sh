#!/usr/bin/env bash
# 开发环境引导：把项目内便携工具链置于 PATH 最前，不改动系统环境。
#
#   source scripts/dev-env.sh
#
# 提供：Go 1.27.4（.tools/go）+ MinGW-w64 gcc（.tools/mingw64，供 cgo / -race）。
# 工具链不进版本库，重装方式见 scripts/README.md。

_sip_root="$(cd "$(dirname "${BASH_SOURCE[0]:-$0}")/.." && pwd)"

if [ -x "$_sip_root/.tools/go/bin/go" ] || [ -x "$_sip_root/.tools/go/bin/go.exe" ]; then
  PATH="$_sip_root/.tools/go/bin:$PATH"
else
  echo "dev-env: 未找到 .tools/go/bin/go，回退到系统 go" >&2
fi

if [ -d "$_sip_root/.tools/mingw64/bin" ]; then
  PATH="$_sip_root/.tools/mingw64/bin:$PATH"
  # -race 依赖 cgo，必须有 C 编译器
  export CGO_ENABLED=1
  export CC="${CC:-gcc}"
  # 这套 gcc 是 msys2 的 ucrt64 构建，编译期 sysroot 硬编码为 /ucrt64；
  # 挪到 .tools/mingw64 后必须显式指回本地目录，否则找不到 stddef.h / crt。
  if command -v cygpath >/dev/null 2>&1; then
    _mingw_mixed="$(cygpath -m "$_sip_root/.tools/mingw64")"
  else
    _mingw_mixed="$_sip_root/.tools/mingw64"
  fi
  export CGO_CFLAGS="${CGO_CFLAGS:-} --sysroot=$_mingw_mixed"
  export CGO_LDFLAGS="${CGO_LDFLAGS:-} --sysroot=$_mingw_mixed"
else
  echo "dev-env: 未找到 .tools/mingw64，-race 不可用（cgo 需要 gcc）" >&2
fi

export PATH
# 禁止 go 自动联网切换工具链，避免 go.mod 里的 go 版本触发下载
export GOTOOLCHAIN="${GOTOOLCHAIN:-local}"

# 构建缓存与临时文件放项目内：部分 Windows 环境 %TEMP% / go-build 会出现
# Access is denied，导致 cgo 与 -race 无端失败。
if command -v cygpath >/dev/null 2>&1; then
  _sip_tmp="$(cygpath -m "$_sip_root/.tmpgo")"
  _sip_cache="$(cygpath -m "$_sip_root/.gocache")"
else
  _sip_tmp="$_sip_root/.tmpgo"
  _sip_cache="$_sip_root/.gocache"
fi
mkdir -p "$_sip_root/.tmpgo" "$_sip_root/.gocache"
export GOTMPDIR="${GOTMPDIR:-$_sip_tmp}"
export GOCACHE="${GOCACHE:-$_sip_cache}"
export TMP="$_sip_tmp"
export TEMP="$_sip_tmp"

if [ "${BASH_SOURCE[0]}" != "$0" ]; then
  echo "dev-env: go=$(command -v go) gcc=$(command -v gcc 2>/dev/null || echo none) CGO_ENABLED=${CGO_ENABLED:-0}"
fi

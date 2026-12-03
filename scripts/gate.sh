#!/usr/bin/env bash
# 本地门禁：与 CI 同一套检查，逐项独立报告（T38 / 里程碑 DoD）。
#
#   bash scripts/gate.sh          # 全量
#   bash scripts/gate.sh fast     # 跳过 -race 与交叉编译
#
# 退出码：0 全绿；非 0 表示有门禁未通过（失败项已在汇总里标红）。

set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]:-$0}")/.." && pwd)"
# shellcheck source=/dev/null
source "$ROOT/scripts/dev-env.sh"

MODE="${1:-full}"
cd "$ROOT/sip" || exit 1

fail=0
declare -a FAILED=()

step() {
  local name="$1"; shift
  printf '\n=== %s ===\n' "$name"
  if "$@"; then
    printf 'PASS  %s\n' "$name"
  else
    printf 'FAIL  %s\n' "$name"
    fail=1
    FAILED+=("$name")
  fi
}

check_gofmt() {
  local out
  out="$(gofmt -l . 2>&1)"
  if [ -n "$out" ]; then
    printf 'gofmt 需要格式化：\n%s\n' "$out"
    return 1
  fi
  return 0
}

check_toolchain() {
  go version || return 1
  if [ "$MODE" = "full" ]; then
    gcc --version | head -1 || { echo "缺少 gcc：-race 需要 cgo"; return 1; }
  fi
}

check_vet() { go vet ./...; }
check_build() { go build ./...; }
check_build_cgo0() { CGO_ENABLED=0 go build -trimpath -o /dev/null ./cmd/sip; }
check_test() { go test ./...; }
check_race() { go test -race ./...; }

step "工具链" check_toolchain
step "gofmt" check_gofmt
step "go vet" check_vet
step "go build" check_build
step "go test" check_test
if [ "$MODE" = "full" ]; then
  step "go build (CGO_ENABLED=0 单文件)" check_build_cgo0
  step "go test -race" check_race
fi

printf '\n========== 汇总 ==========\n'
if [ "$fail" -eq 0 ]; then
  printf '全部通过（mode=%s）\n' "$MODE"
  exit 0
fi
printf '未通过（mode=%s）：\n' "$MODE"
printf '  - %s\n' "${FAILED[@]}"
exit 1

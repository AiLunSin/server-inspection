#!/usr/bin/env bash
# 端到端验收（T40）：演示模式启动 → 登录 → 页面/导出/API/告警确认。
set -u

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT/sip" || exit 1
# shellcheck disable=SC1091
source "$ROOT/scripts/dev-env.sh" >/dev/null 2>&1 || true

PORT="${ACCEPT_PORT:-18090}"
BIN="dist/sip-acceptance"
case "$(uname -s)" in
  MINGW*|MSYS*|CYGWIN*) BIN="$BIN.exe" ;;
esac

CURL="curl"
if command -v curl.exe >/dev/null 2>&1; then CURL="curl.exe"; fi

PASS=0
FAIL=0
ok()  { PASS=$((PASS + 1)); printf 'PASS  %s\n' "$1"; }
bad() { FAIL=$((FAIL + 1)); printf 'FAIL  %s\n' "$1"; }

echo "== build =="
if CGO_ENABLED=0 go build -trimpath -o "$BIN" ./cmd/sip; then
  ok "build single binary"
else
  bad "build single binary"
  exit 1
fi

LOG="$(mktemp)"
COOKIE="$(mktemp)"
PID=""
cleanup() {
  if [ -n "$PID" ]; then
    kill "$PID" 2>/dev/null || true
    if command -v taskkill.exe >/dev/null 2>&1; then
      taskkill.exe //PID "$PID" //F >/dev/null 2>&1 || true
    fi
    wait "$PID" 2>/dev/null || true
  fi
  rm -f "$LOG" "$COOKIE"
  rm -rf .sip-demo-*
}
trap cleanup EXIT

"$BIN" --demo --listen ":$PORT" >"$LOG" 2>&1 &
PID=$!

BASE="http://127.0.0.1:$PORT"
UP=0
for _ in $(seq 1 50); do
  CODE="$("$CURL" -s -o /dev/null -w '%{http_code}' "$BASE/healthz" 2>/dev/null || true)"
  if [ "$CODE" = "200" ]; then UP=1; break; fi
  sleep 0.2
done
if [ "$UP" = "1" ]; then ok "service up"; else bad "service up"; cat "$LOG"; exit 1; fi

code_check() {
  local name="$1" url="$2" want="$3" got
  got="$("$CURL" -s -o /dev/null -w '%{http_code}' "$url" 2>/dev/null || true)"
  if [ "$got" = "$want" ]; then ok "$name ($got)"; else bad "$name ($got != $want)"; fi
}

auth_code_check() {
  local name="$1" url="$2" want="$3" got
  got="$("$CURL" -s -b "$COOKIE" -o /dev/null -w '%{http_code}' "$url" 2>/dev/null || true)"
  if [ "$got" = "$want" ]; then ok "$name ($got)"; else bad "$name ($got != $want)"; fi
}

body_check() {
  local name="$1" url="$2" needle="$3" tmp
  tmp="$(mktemp)"
  "$CURL" -s -b "$COOKIE" -o "$tmp" "$url"
  if grep -q "$needle" "$tmp"; then ok "$name"; else bad "$name"; fi
  rm -f "$tmp"
}

echo "== checks =="
code_check "healthz" "$BASE/healthz" 200
code_check "readyz" "$BASE/readyz" 200
code_check "api unauthorized" "$BASE/api/v1/hosts" 401

LOGIN="$("$CURL" -s -c "$COOKIE" -o /dev/null -w '%{http_code}' \
  -d 'username=admin&password=demo' "$BASE/login" 2>/dev/null || true)"
if [ "$LOGIN" = "302" ]; then ok "login"; else bad "login ($LOGIN != 302)"; fi

body_check "overview" "$BASE/" "总览"
body_check "hosts list" "$BASE/hosts" "web-01"
body_check "host detail" "$BASE/hosts/web-01" "主机 web-01"
body_check "runs list" "$BASE/runs" "rpt_demo_critical"
body_check "run detail" "$BASE/runs/rpt_demo_critical" "rpt_demo_critical"
body_check "export markdown" "$BASE/runs/rpt_demo_critical/export?fmt=md" "# 巡检报告"
auth_code_check "export html" "$BASE/runs/rpt_demo_critical/export?fmt=html" 200
auth_code_check "export unsupported" "$BASE/runs/rpt_demo_critical/export?fmt=pdf" 400
body_check "alerts" "$BASE/alerts" "alt_demo_firing"
body_check "api hosts" "$BASE/api/v1/hosts" "web-01"

ACK="$("$CURL" -s -b "$COOKIE" -o /dev/null -w '%{http_code}' \
  -X POST "$BASE/alerts/alt_demo_firing/ack" 2>/dev/null || true)"
if [ "$ACK" = "302" ]; then ok "alert ack"; else bad "alert ack ($ACK != 302)"; fi
body_check "alert acked" "$BASE/alerts" "acked"

echo
echo "PASS=$PASS FAIL=$FAIL"
[ "$FAIL" -eq 0 ]
# 开发环境引导（PowerShell）：把项目内便携工具链置于 PATH 最前。
#
#   . .\scripts\dev-env.ps1
#
# 与 scripts/dev-env.sh 等价，供 PowerShell / cmd 使用。

$root = Split-Path -Parent $PSScriptRoot

$goBin = Join-Path $root '.tools\go\bin'
$mingwBin = Join-Path $root '.tools\mingw64\bin'

if (Test-Path (Join-Path $goBin 'go.exe')) {
    $env:PATH = "$goBin;$env:PATH"
} else {
    Write-Warning "未找到 .tools\go\bin\go.exe，回退到系统 go"
}

if (Test-Path $mingwBin) {
    $env:PATH = "$mingwBin;$env:PATH"
    $env:CGO_ENABLED = '1'
    if (-not $env:CC) { $env:CC = 'gcc' }
    # msys2 ucrt64 的 sysroot 硬编码为 /ucrt64，搬走后必须显式指回本地目录
    $sysroot = Join-Path $root '.tools\mingw64'
    $env:CGO_CFLAGS = "$env:CGO_CFLAGS --sysroot=$sysroot"
    $env:CGO_LDFLAGS = "$env:CGO_LDFLAGS --sysroot=$sysroot"
} else {
    Write-Warning "未找到 .tools\mingw64，-race 不可用（cgo 需要 gcc）"
}

if (-not $env:GOTOOLCHAIN) { $env:GOTOOLCHAIN = 'local' }

# 构建缓存与临时文件放项目内，规避系统 %TEMP% 权限问题
$tmp = Join-Path $root '.tmpgo'
$cache = Join-Path $root '.gocache'
New-Item -ItemType Directory -Force -Path $tmp, $cache | Out-Null
$env:GOTMPDIR = $tmp
$env:GOCACHE = $cache
$env:TMP = $tmp
$env:TEMP = $tmp

$go = (Get-Command go -ErrorAction SilentlyContinue).Source
$gcc = (Get-Command gcc -ErrorAction SilentlyContinue).Source
Write-Host "dev-env: go=$go gcc=$gcc CGO_ENABLED=$env:CGO_ENABLED"

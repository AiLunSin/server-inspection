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
} else {
    Write-Warning "未找到 .tools\mingw64，-race 不可用（cgo 需要 gcc）"
}

if (-not $env:GOTOOLCHAIN) { $env:GOTOOLCHAIN = 'local' }

$go = (Get-Command go -ErrorAction SilentlyContinue).Source
$gcc = (Get-Command gcc -ErrorAction SilentlyContinue).Source
Write-Host "dev-env: go=$go gcc=$gcc CGO_ENABLED=$env:CGO_ENABLED"

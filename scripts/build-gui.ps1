# 构建带图形界面的 Windows 可执行文件（单文件同时支持 GUI 与 TUI）。
# 用法: pwsh scripts/build-gui.ps1 [-Version 4.0.4] [-OutDir dist]
param(
    [string]$Version = "",
    [string]$OutDir = "dist"
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

if (-not $Version) {
    $line = Select-String -Path "internal/version/version.go" -Pattern '^const Current = "(.*)"' | Select-Object -First 1
    if ($line) { $Version = $line.Matches[0].Groups[1].Value }
}

New-Item -ItemType Directory -Force -Path $OutDir | Out-Null

$ldflags = "-s -w -X github.com/hangone/WeBan/internal/version.BuildVersion=$Version"
$out = Join-Path $OutDir "WeBan-gui-windows-amd64.exe"

Write-Host "构建 $out (版本 $Version)"
$env:CGO_ENABLED = "0"
& go build -tags "gui production" -trimpath -ldflags $ldflags -o $out .

if ($LASTEXITCODE -ne 0) { throw "go build 失败" }
Write-Host "完成：$out"

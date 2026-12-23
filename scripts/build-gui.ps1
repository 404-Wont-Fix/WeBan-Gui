# 构建带图形界面的 Windows 可执行文件（单文件同时支持 GUI 与 TUI）。
# 默认产出 amd64 / arm64 两个架构。
# 用法: pwsh scripts/build-gui.ps1 [-Version 4.0.4] [-OutDir dist] [-Pack]
param(
    [string]$Version = "",
    [string]$OutDir = "dist",
    [switch]$Pack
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
$targets = @(
    @{ GOARCH = "amd64"; Name = "amd64" },
    @{ GOARCH = "arm64"; Name = "arm64" }
)

$env:CGO_ENABLED = "0"
$env:GOOS = "windows"

$upx = $null
if ($Pack) {
    $upx = Get-Command upx -ErrorAction SilentlyContinue
    if (-not $upx) {
        Write-Warning "未找到 upx，跳过压缩。可从 https://upx.github.io 下载后加入 PATH。"
    }
}

foreach ($target in $targets) {
    $env:GOARCH = $target.GOARCH
    $out = Join-Path $OutDir "WeBan-gui-windows-$($target.Name).exe"
    Write-Host "构建 $out (版本 $Version, GOARCH=$($target.GOARCH))"
    & go build -tags "gui production" -trimpath -ldflags $ldflags -o $out .
    if ($LASTEXITCODE -ne 0) { throw "go build 失败：$($target.GOARCH)" }
    $size = (Get-Item $out).Length
    Write-Host ("完成：$out（{0:N1} MB）" -f ($size / 1MB))

    if ($upx) {
        & upx --best --lzma $out
        if ($LASTEXITCODE -ne 0) { throw "upx 压缩失败：$($target.GOARCH)" }
        $packed = (Get-Item $out).Length
        Write-Host ("压缩后：{0:N1} MB（压缩率 {1:N0}%）" -f ($packed / 1MB), ($packed * 100 / $size))
    }
}

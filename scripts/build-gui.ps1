# 构建带图形界面的 Windows 可执行文件（单文件同时支持 GUI 与 TUI）。
# 默认产出 amd64 / arm64 两个架构，并默认用 UPX 压缩（-NoPack 可关闭）。
# 用法: pwsh scripts/build-gui.ps1 [-Version 4.0.4] [-OutDir dist] [-NoPack]
param(
    [string]$Version = "",
    [string]$OutDir = "dist",
    [switch]$Pack,
    [switch]$NoPack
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
$pack = -not $NoPack
if ($pack) {
    $upx = Get-Command upx -ErrorAction SilentlyContinue
    if (-not $upx) {
        Write-Warning "未找到 upx，跳过压缩。可从 https://github.com/upx/upx/releases 下载 5.x 并加入 PATH。"
    } else {
        $verLine = (& $upx.Source --version 2>$null | Select-Object -First 1)
        Write-Host "使用 $verLine 压缩产物"
        Write-Warning "UPX 压缩可能触发部分杀毒软件误报；如需排查请使用 -NoPack 重新构建。"
    }
}

foreach ($target in $targets) {
    $env:GOARCH = $target.GOARCH
    $out = Join-Path $OutDir "WeBan-windows-$($target.Name).exe"
    Write-Host "构建 $out (版本 $Version, GOARCH=$($target.GOARCH))"
    & go build -tags "gui production" -trimpath -ldflags $ldflags -o $out .
    if ($LASTEXITCODE -ne 0) { throw "go build 失败：$($target.GOARCH)" }
    $size = (Get-Item $out).Length
    Write-Host ("完成：$out（{0:N1} MB）" -f ($size / 1MB))

    if ($upx) {
        & $upx.Source --best --lzma $out
        if ($LASTEXITCODE -ne 0) {
            Write-Warning "UPX 不支持 $($target.GOARCH) 或压缩失败，保留未压缩文件。"
        } else {
            $packed = (Get-Item $out).Length
            Write-Host ("压缩后：{0:N1} MB（压缩率 {1:N0}%）" -f ($packed / 1MB), ($packed * 100 / $size))
        }
    }
}

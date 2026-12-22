#!/usr/bin/env bash
# 构建带图形界面的 macOS / Linux 可执行文件。
# macOS 需要 cgo + Xcode；Linux 图形界面不在本期范围内（仅构建 CLI）。
# 用法: ./scripts/build-gui.sh [版本号]
#   PACK=1 时额外用 UPX 压缩 Linux CLI 产物（macOS 保持原样，避免破坏签名）。
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

version="${1:-}"
if [ -z "$version" ]; then
  version="$(sed -n 's/^const Current = "\(.*\)"/\1/p' internal/version/version.go | head -1)"
fi

outdir="dist"
mkdir -p "$outdir"
ldflags="-s -w -X github.com/hangone/WeBan/internal/version.BuildVersion=${version}"

case "$(uname -s)" in
  Darwin)
    arch="$(uname -m)"
    [ "$arch" = "x86_64" ] && arch="amd64" || arch="arm64"
    bin="$outdir/WeBan-gui-darwin-$arch"
    echo "构建 $bin (版本 $version)"
    CGO_ENABLED=1 go build -tags "gui production" -trimpath -ldflags "$ldflags" -o "$bin" .
    cp "$bin" "$outdir/WeBan"

    app="$outdir/WeBan.app"
    rm -rf "$app"
    mkdir -p "$app/Contents/MacOS"
    cp "$bin" "$app/Contents/MacOS/WeBan"
    cat > "$app/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key><string>WeBan</string>
  <key>CFBundleDisplayName</key><string>WeBan</string>
  <key>CFBundleIdentifier</key><string>com.hangone.weban</string>
  <key>CFBundleVersion</key><string>${version}</string>
  <key>CFBundleShortVersionString</key><string>${version}</string>
  <key>CFBundleExecutable</key><string>WeBan</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>LSMinimumSystemVersion</key><string>12.0</string>
  <key>NSHighResolutionCapable</key><true/>
</dict>
</plist>
PLIST
    codesign --force --deep -s - "$app" >/dev/null 2>&1 || echo "警告：ad-hoc 签名失败，可手动 codesign"
    (cd "$outdir" && zip -qr "WeBan-gui-macos-$arch.app.zip" "WeBan.app")
    rm -rf "$app" "$outdir/WeBan"
    echo "完成：$outdir/WeBan-gui-darwin-$arch、$outdir/WeBan-gui-macos-$arch.app.zip"
    ;;
  *)
    echo "Linux 暂不提供图形界面，构建纯 CLI。"
    arch="$(uname -m)"
    [ "$arch" = "x86_64" ] && arch="amd64" || arch="arm64"
    CGO_ENABLED=0 go build -trimpath -ldflags "$ldflags" -o "$outdir/WeBan-gui-linux-$arch" .
    if [ "${PACK:-0}" = "1" ] && command -v upx >/dev/null 2>&1; then
      upx --best --lzma "$outdir/WeBan-gui-linux-$arch" >/dev/null
    fi
    echo "完成：$outdir/WeBan-gui-linux-$arch"
    ;;
esac

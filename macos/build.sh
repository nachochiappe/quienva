#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."

export MACOSX_DEPLOYMENT_TARGET=14.0
app="dist/QuienVa.app"
contents="$app/Contents"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$contents"/{MacOS,Helpers,Resources} "$tmp/QuienVa.iconset"
cp macos/Info.plist "$contents/"
cp internal/i18n/messages.json "$contents/Resources/"
cp -R macos/{en,es}.lproj "$contents/Resources/"

for arch in arm64 x86_64; do
    CGO_ENABLED=0 GOARCH=${arch/x86_64/amd64} go build -trimpath -ldflags="-s -w" -o "$tmp/core-$arch" ./cmd/helper
    xcrun swiftc -target "$arch-apple-macos${MACOSX_DEPLOYMENT_TARGET}" -O -parse-as-library \
        macos/Sources/*.swift -o "$tmp/ui-$arch"
done
xcrun lipo -create "$tmp"/core-* -output "$contents/Helpers/quienva-core"
xcrun lipo -create "$tmp"/ui-* -output "$contents/MacOS/QuienVa"
xcrun swift macos/Icon.swift "$tmp/QuienVa.iconset"
iconutil --convert icns "$tmp/QuienVa.iconset" -o "$contents/Resources/QuienVa.icns"
codesign --force --sign - "$contents/Helpers/quienva-core"
codesign --force --sign - "$app"
codesign --verify --deep --strict "$app"
ditto -c -k --keepParent "$app" dist/QuienVa-macOS.zip
echo "App lista en $app y dist/QuienVa-macOS.zip"

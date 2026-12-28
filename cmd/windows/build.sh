#!/bin/sh
set -eu
cd "$(dirname "$0")/../.."
mkdir -p dist
resource=cmd/windows/app_windows_amd64.syso
trap 'rm -f "$resource"' EXIT
go run github.com/akavel/rsrc@v0.10.2 -arch amd64 -manifest cmd/windows/app.manifest \
  -ico cmd/windows/bell.ico,cmd/windows/alert.ico -o "$resource"
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags='-H=windowsgui -s -w' -o dist/QuienVa.exe ./cmd/windows

#!/usr/bin/env bash
# Linux/macOS/git-bash 下的构建：产物都落到 build/，darwin-arm64 那份是远端 git 替身
set -euo pipefail
cd "$(dirname "$0")"
mkdir -p build
echo "windows/amd64 -> ccr.exe"
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o ccr.exe ./cmd/ccr
echo "darwin/arm64  -> build/ccr-darwin-arm64"
GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o build/ccr-darwin-arm64 ./cmd/ccr
if [ "${1:-}" = "--all" ]; then
  echo "darwin/amd64  -> build/ccr-darwin-amd64"
  GOOS=darwin GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o build/ccr-darwin-amd64 ./cmd/ccr
  echo "linux/amd64   -> build/ccr-linux-amd64"
  GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o build/ccr-linux-amd64 ./cmd/ccr
fi
cp build/ccr-darwin-arm64 ./ccr-darwin-arm64
echo "完成：ccr.exe + ccr-darwin-arm64"

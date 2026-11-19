# 构建 ccr：本机二进制 + 远端 git 替身（同一份代码，不同平台）
#   .\build.ps1            只出 windows + darwin-arm64
#   .\build.ps1 -All       额外出 darwin-amd64、linux-amd64（调试用）
# 产物放在 build\ ，其中 ccr-darwin-arm64 是 ccr init 要部署到 Mac 的替身。
param([switch]$All)
$ErrorActionPreference = "Stop"

$root = $PSScriptRoot
Push-Location $root
try {
  New-Item -ItemType Directory -Force build | Out-Null

  Write-Host "windows/amd64 -> ccr.exe"
  go build -trimpath -ldflags "-s -w" -o ccr.exe ./cmd/ccr

  Write-Host "darwin/arm64  -> build/ccr-darwin-arm64（远端 git 替身）"
  $env:GOOS = "darwin"; $env:GOARCH = "arm64"
  go build -trimpath -ldflags "-s -w" -o build/ccr-darwin-arm64 ./cmd/ccr

  if ($All) {
    $env:GOARCH = "amd64"
    Write-Host "darwin/amd64  -> build/ccr-darwin-amd64"
    go build -trimpath -ldflags "-s -w" -o build/ccr-darwin-amd64 ./cmd/ccr

    $env:GOOS = "linux"; $env:GOARCH = "amd64"
    Write-Host "linux/amd64   -> build/ccr-linux-amd64（拿非 mac 机器验证用）"
    go build -trimpath -ldflags "-s -w" -o build/ccr-linux-amd64 ./cmd/ccr
  }

  # 让 ccr init 不用加参数就能找到替身
  Copy-Item build/ccr-darwin-arm64 ./ccr-darwin-arm64 -Force
  Write-Host ""
  Write-Host "完成：ccr.exe + ccr-darwin-arm64（同目录，init 会自动部署）"
  go version
} finally {
  Remove-Item Env:GOOS, Env:GOARCH -ErrorAction SilentlyContinue
  Pop-Location
}

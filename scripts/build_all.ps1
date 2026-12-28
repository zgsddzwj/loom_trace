$ErrorActionPreference = "Stop"

$Root = Split-Path -Parent $PSScriptRoot
$GoBin = Join-Path $env:USERPROFILE ".local\go\bin"
if (Test-Path (Join-Path $GoBin "go.exe")) {
    $env:PATH = "$GoBin;$env:PATH"
}
$env:GOPROXY = "https://goproxy.cn,direct"
$env:CGO_ENABLED = "0"

Write-Host "==> 1. Building Web SPA into cmd/loom-server/web_dist ..." -ForegroundColor Cyan
Set-Location (Join-Path $Root "web")
npm run build
if ($LASTEXITCODE -ne 0) { throw "Web build failed" }
New-Item -ItemType File -Path (Join-Path $Root "cmd\loom-server\web_dist\.keep") -Force | Out-Null

Write-Host "==> 2. Running Go unit tests ..." -ForegroundColor Cyan
Set-Location $Root
go test -v ./...
if ($LASTEXITCODE -ne 0) { throw "Go tests failed" }

$DistDir = Join-Path $Root "dist"
$AgentsDir = Join-Path $DistDir "agents"
New-Item -ItemType Directory -Path $AgentsDir -Force | Out-Null

Write-Host "==> 3. Cross-compiling loom-server (linux/amd64) ..." -ForegroundColor Cyan
$env:GOOS = "linux"
$env:GOARCH = "amd64"
go build -trimpath -ldflags="-s -w" -o (Join-Path $DistDir "loom-server-linux-amd64") ./cmd/loom-server
if ($LASTEXITCODE -ne 0) { throw "loom-server build failed" }

$targets = @(
    @{ os = "windows"; arch = "amd64"; ext = ".exe" },
    @{ os = "darwin";  arch = "arm64"; ext = "" },
    @{ os = "darwin";  arch = "amd64"; ext = "" },
    @{ os = "linux";   arch = "amd64"; ext = "" },
    @{ os = "linux";   arch = "arm64"; ext = "" }
)

foreach ($t in $targets) {
    $outFile = Join-Path $AgentsDir "loom-agent-$($t.os)-$($t.arch)$($t.ext)"
    Write-Host "==> 4. Cross-compiling loom-agent ($($t.os)/$($t.arch)) ..." -ForegroundColor Cyan
    $env:GOOS = $t.os
    $env:GOARCH = $t.arch
    go build -trimpath -ldflags="-s -w" -o $outFile ./cmd/loom-agent
    if ($LASTEXITCODE -ne 0) { throw "loom-agent build failed for $($t.os)/$($t.arch)" }
}

Get-ChildItem $DistDir -Recurse -File | Select-Object FullName, @{N="SizeMB";E={[math]::Round($_.Length/1MB,2)}} | Format-Table -AutoSize
Write-Host "ALL_BUILDS_SUCCEEDED" -ForegroundColor Green

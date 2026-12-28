param(
    [Parameter(Mandatory = $true)]
    [string]$ServerHost,
    [int]$ServerPort = 22,
    [string]$ServerUser = "ubuntu",
    [string]$SshKey = "$HOME\.ssh\id_ed25519",
    [string]$PublicBaseUrl = "https://your-domain.com/loom",
    [string]$Passcode = ""
)

$ErrorActionPreference = "Stop"

$Root = Split-Path -Parent $PSScriptRoot
$DistDir = Join-Path $Root "dist"
$RemoteApp = "/home/$ServerUser/apps/loom_trace"

if (-not (Test-Path (Join-Path $DistDir "loom-server-linux-amd64"))) {
    throw "Missing dist/loom-server-linux-amd64. Run scripts/build_all.ps1 first."
}

$SshTarget = "$ServerUser@$ServerHost"
Write-Host "==> 1. Creating remote directories on $SshTarget ..." -ForegroundColor Cyan
ssh -i $SshKey -p $ServerPort -o BatchMode=yes $SshTarget "mkdir -p $RemoteApp/bin $RemoteApp/agents $RemoteApp/data"
if ($LASTEXITCODE -ne 0) { throw "Remote mkdir failed" }

Write-Host "==> 2. Uploading loom-server and cross-platform loom-agent binaries ..." -ForegroundColor Cyan
scp -i $SshKey -P $ServerPort -o BatchMode=yes (Join-Path $DistDir "loom-server-linux-amd64") "${SshTarget}:$RemoteApp/bin/loom-server.new"
if ($LASTEXITCODE -ne 0) { throw "Upload loom-server failed" }

scp -i $SshKey -P $ServerPort -o BatchMode=yes (Join-Path $DistDir "agents\*") "${SshTarget}:$RemoteApp/agents/"
if ($LASTEXITCODE -ne 0) { throw "Upload agents failed" }

if (-not $Passcode) {
    $Passcode = "loom-" + (-join ((48..57) + (97..102) | Get-Random -Count 8 | ForEach-Object { [char]$_ }))
}

Write-Host "==> 3. Configuring systemd service (127.0.0.1:8084, MemoryMax=96M) ..." -ForegroundColor Cyan

$remoteScript = @"
set -euo pipefail
chmod +x $RemoteApp/bin/loom-server.new
chmod +x $RemoteApp/agents/loom-agent-linux-* $RemoteApp/agents/loom-agent-darwin-* 2>/dev/null || true

if [ ! -f $RemoteApp/loom.env ]; then
  cat > $RemoteApp/loom.env <<'ENVEOF'
LISTEN_ADDR=127.0.0.1:8084
DATA_DIR=$RemoteApp/data
AGENT_BIN_DIR=$RemoteApp/agents
PUBLIC_BASE_URL=$PublicBaseUrl
ADMIN_PASSCODE=$Passcode
GOMEMLIMIT=64MiB
ENVEOF
  chmod 600 $RemoteApp/loom.env
fi

cat > /tmp/loom-trace.service <<'SVCEOF'
[Unit]
Description=LoomTrace AI Usage & Quota Monitoring Server
After=network-online.target

[Service]
Type=simple
User=$ServerUser
WorkingDirectory=$RemoteApp
EnvironmentFile=$RemoteApp/loom.env
ExecStart=$RemoteApp/bin/loom-server
Restart=always
RestartSec=3
MemoryMax=96M

[Install]
WantedBy=multi-user.target
SVCEOF

sudo mv /tmp/loom-trace.service /etc/systemd/system/loom-trace.service
sudo systemctl stop loom-trace 2>/dev/null || true
mv $RemoteApp/bin/loom-server.new $RemoteApp/bin/loom-server
sudo systemctl daemon-reload
sudo systemctl enable --now loom-trace
sleep 1
sudo systemctl is-active loom-trace

echo "=== HEALTH ==="
curl -fsS http://127.0.0.1:8084/healthz
echo ""
"@

$remoteScript -replace "`r`n", "`n" | ssh -i $SshKey -p $ServerPort -o BatchMode=yes $SshTarget "bash -s"
if ($LASTEXITCODE -ne 0) { throw "Remote deployment script failed" }

Write-Host "==> Deployment completed! Configure your Nginx/Caddy reverse proxy to forward /loom/ -> http://127.0.0.1:8084 (see README.md)." -ForegroundColor Green
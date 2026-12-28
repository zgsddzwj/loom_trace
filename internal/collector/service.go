package collector

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// InstallBackgroundService registers loom-agent to run silently in the background on boot
// and launches it immediately across Windows, macOS, and Linux without requiring admin privileges.
func InstallBackgroundService(binPath string) error {
	absBin, err := filepath.Abs(binPath)
	if err != nil {
		absBin = binPath
	}
	switch runtime.GOOS {
	case "windows":
		return installWindowsService(absBin)
	case "darwin":
		return installMacService(absBin)
	default:
		return installLinuxService(absBin)
	}
}

func installWindowsService(binPath string) error {
	stateDir := StateDir()
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return err
	}
	// Hidden VBScript launcher prevents any console window flash on login
	vbsPath := filepath.Join(stateDir, "run-hidden.vbs")
	escapedBin := strings.ReplaceAll(binPath, `"`, `""`)
	vbsContent := fmt.Sprintf(
		"Set WshShell = CreateObject(\"WScript.Shell\")\r\nWshShell.Run \"\"\"%s\"\" daemon --interval 60s\", 0, False\r\n",
		escapedBin,
	)
	if err := os.WriteFile(vbsPath, []byte(vbsContent), 0o644); err != nil {
		return err
	}

	// Copy to Windows Startup folder for zero-UAC auto-start at login
	appData := os.Getenv("APPDATA")
	if appData != "" {
		startupDir := filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "Startup")
		if _, err := os.Stat(startupDir); err == nil {
			startupVbs := filepath.Join(startupDir, "LoomTraceAgent.vbs")
			_ = os.WriteFile(startupVbs, []byte(vbsContent), 0o644)
		}
	}

	// Detach cleanly under WmiPrvSE.exe so the daemon survives parent terminal/job-object exit
	psCmd := fmt.Sprintf(
		`$p = '%s'; Invoke-CimMethod -ClassName Win32_Process -MethodName Create -Arguments @{ CommandLine = ('wscript.exe "' + $p + '"') } | Out-Null`,
		strings.ReplaceAll(vbsPath, `'`, `''`),
	)
	if err := exec.Command("powershell.exe", "-NoProfile", "-WindowStyle", "Hidden", "-Command", psCmd).Run(); err == nil {
		return nil
	}

	// Fallback: direct wscript start
	cmd := exec.Command("wscript.exe", vbsPath)
	return cmd.Start()
}

func installMacService(binPath string) error {
	home, _ := os.UserHomeDir()
	agentsDir := filepath.Join(home, "Library", "LaunchAgents")
	if err := os.MkdirAll(agentsDir, 0o755); err != nil {
		return err
	}
	logPath := filepath.Join(StateDir(), "agent.log")
	plistPath := filepath.Join(agentsDir, "com.loomtrace.agent.plist")
	plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>com.loomtrace.agent</string>
  <key>ProgramArguments</key>
  <array>
    <string>%s</string>
    <string>daemon</string>
    <string>--interval</string>
    <string>60s</string>
  </array>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><true/>
  <key>StandardOutPath</key><string>%s</string>
  <key>StandardErrorPath</key><string>%s</string>
</dict>
</plist>
`, binPath, logPath, logPath)
	if err := os.WriteFile(plistPath, []byte(plist), 0o644); err != nil {
		return err
	}
	_ = exec.Command("launchctl", "unload", plistPath).Run()
	return exec.Command("launchctl", "load", "-w", plistPath).Run()
}

func installLinuxService(binPath string) error {
	home, _ := os.UserHomeDir()
	user := os.Getenv("USER")
	if user == "" {
		user = filepath.Base(home)
	}

	// 1. Prefer system-level systemd if passwordless sudo is available (survives headless SSH logout without lingering!)
	if exec.Command("sudo", "-n", "true").Run() == nil {
		unit := fmt.Sprintf(`[Unit]
Description=LoomTrace AI Usage Collector Agent
After=network-online.target

[Service]
Type=simple
User=%s
Environment=HOME=%s
Environment=GOMEMLIMIT=32MiB
ExecStart=%s daemon --interval 60s
Restart=always
RestartSec=10
MemoryMax=48M

[Install]
WantedBy=multi-user.target
`, user, home, binPath)
		tmpUnit := filepath.Join(StateDir(), "loom-agent.service")
		if err := os.WriteFile(tmpUnit, []byte(unit), 0o644); err == nil {
			if exec.Command("sudo", "-n", "cp", tmpUnit, "/etc/systemd/system/loom-agent.service").Run() == nil {
				_ = exec.Command("sudo", "-n", "systemctl", "daemon-reload").Run()
				if err := exec.Command("sudo", "-n", "systemctl", "enable", "--now", "loom-agent").Run(); err == nil {
					_ = exec.Command("sudo", "-n", "systemctl", "restart", "loom-agent").Run()
					return nil
				}
			}
		}
	}

	// 2. Try user-level systemd
	userDir := filepath.Join(home, ".config", "systemd", "user")
	if err := os.MkdirAll(userDir, 0o755); err == nil {
		unitPath := filepath.Join(userDir, "loom-agent.service")
		unit := fmt.Sprintf(`[Unit]
Description=LoomTrace AI Usage Collector Agent
After=network-online.target

[Service]
Type=simple
Environment=GOMEMLIMIT=32MiB
ExecStart=%s daemon --interval 60s
Restart=always
RestartSec=10

[Install]
WantedBy=default.target
`, binPath)
		if err := os.WriteFile(unitPath, []byte(unit), 0o644); err == nil {
			_ = exec.Command("systemctl", "--user", "daemon-reload").Run()
			if exec.Command("systemctl", "--user", "enable", "--now", "loom-agent").Run() == nil {
				return nil
			}
		}
	}

	// 3. Fallback: background nohup process
	logFile, err := os.OpenFile(filepath.Join(StateDir(), "agent.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	cmd := exec.Command(binPath, "daemon", "--interval", "60s")
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	return cmd.Start()
}

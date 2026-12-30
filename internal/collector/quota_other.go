//go:build !windows

package collector

import "os/exec"

func hideConsoleWindow(cmd *exec.Cmd) {}

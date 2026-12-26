//go:build !windows

package main

import (
	"fmt"
	"os/exec"
	"runtime"

	"gleam-ide/internal/server"
)

func attachDesktopHooks(_ *server.IDEServer) {}

func runNativeDesktopApp(targetURL, _ string) error {
	if runtime.GOOS == "darwin" {
		_ = exec.Command("open", targetURL).Start()
	} else {
		_ = exec.Command("xdg-open", targetURL).Start()
	}
	return fmt.Errorf("headless fallback")
}

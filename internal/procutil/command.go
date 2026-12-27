package procutil

import (
	"context"
	"os/exec"
)

// Command creates an *exec.Cmd pre-configured with HideWindow (CREATE_NO_WINDOW on Windows)
// so child CLI processes can never flash a console window in the desktop GUI app.
func Command(name string, arg ...string) *exec.Cmd {
	cmd := exec.Command(name, arg...)
	HideWindow(cmd)
	return cmd
}

// CommandContext creates a context-bound *exec.Cmd pre-configured with HideWindow (CREATE_NO_WINDOW on Windows).
func CommandContext(ctx context.Context, name string, arg ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, arg...)
	HideWindow(cmd)
	return cmd
}
